package outbox_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"GoShop/core"
	"GoShop/internal/outbox"
	"GoShop/internal/testutil"
	"GoShop/models"

	"github.com/nats-io/nats.go"
)

// MockJetStream 利用 Go 的接口嵌入机制，只重写需要用的 Publish 方法
type MockJetStream struct {
	nats.JetStreamContext
	PublishFunc func(subj string, data []byte, opts ...nats.PubOpt) (*nats.PubAck, error)
}

func (m *MockJetStream) Publish(subj string, data []byte, opts ...nats.PubOpt) (*nats.PubAck, error) {
	if m.PublishFunc != nil {
		return m.PublishFunc(subj, data, opts...)
	}
	return nil, nil
}

func TestNatsRecoveryAndOutboxRetry(t *testing.T) {
	db := testutil.SetupTestDB(t)
	publisher := outbox.NewPublisher(db, nil)
	ctx := context.Background()

	eventID := "evt-nats-recovery-test-01"

	// 准备一条待发送的 outbox 消息
	event := models.OutboxEvent{
		EventID:       eventID,
		AggregateType: "order",
		AggregateID:   "10001",
		EventType:     "created",
		RequestID:     "rid-outbox-publish",
		Payload:       `{"orderId":"10001"}`,
		Status:        models.OutboxStatusPending,
		NextRetryAt:   time.Now().Add(-1 * time.Minute), // 确保在当前时间之前
	}
	if err := db.Create(&event).Error; err != nil {
		t.Fatalf("failed to create test outbox event: %v", err)
	}

	// 1. 模拟 NATS 断开连接 (置空 core.JetStream)
	origJS := core.JetStream
	core.JetStream = nil
	defer func() {
		core.JetStream = origJS // 还原全局变量
	}()

	// 执行发布
	err := publisher.PublishPending(ctx, 10)
	if err != nil {
		t.Fatalf("PublishPending failed: %v", err)
	}

	// 验证事件状态：由于发送失败，应该仍留在 pending/failed，且重试次数+1，记录错误原因
	var dbEvent models.OutboxEvent
	db.First(&dbEvent, "event_id = ?", eventID)
	if dbEvent.Status == models.OutboxStatusSent {
		t.Error("expected event to remain unsent (status pending/failed), but got status sent")
	}
	if dbEvent.RetryCount != 1 {
		t.Errorf("expected retry count to be 1, got %d", dbEvent.RetryCount)
	}
	if dbEvent.ErrorMessage != "nats: no connection" {
		t.Errorf("expected error message to be 'nats: no connection', got '%s'", dbEvent.ErrorMessage)
	}

	// 2. 模拟 NATS 恢复连接 (注入 MockJetStream)
	publishedCalled := false
	mockJS := &MockJetStream{
		PublishFunc: func(subj string, data []byte, opts ...nats.PubOpt) (*nats.PubAck, error) {
			publishedCalled = true
			if subj != "goshop.events.order.created" {
				t.Errorf("expected subject 'goshop.events.order.created', got '%s'", subj)
			}
			var msg map[string]interface{}
			if err := json.Unmarshal(data, &msg); err != nil {
				t.Fatalf("published message is not JSON: %v", err)
			}
			if msg["request_id"] != "rid-outbox-publish" {
				t.Fatalf("expected published request_id, got %v", msg["request_id"])
			}
			return nil, nil
		},
	}
	core.JetStream = mockJS

	// 为测试能立刻再次处理，手动重设 next_retry_at 为过去的时间
	db.Model(&models.OutboxEvent{}).Where("event_id = ?", eventID).Update("next_retry_at", time.Now().Add(-1*time.Minute))

	// 重新触发发布
	err = publisher.PublishPending(ctx, 10)
	if err != nil {
		t.Fatalf("second PublishPending failed: %v", err)
	}

	if !publishedCalled {
		t.Error("expected MockJetStream.Publish to be called, but it wasn't")
	}

	// 验证最终状态：应该已经被成功发送，status 翻转为 Sent，且错误信息被置空，processed_at 被填充
	db.First(&dbEvent, "event_id = ?", eventID)
	if dbEvent.Status != models.OutboxStatusSent {
		t.Errorf("expected event status to be OutboxStatusSent, got %d", dbEvent.Status)
	}
	if dbEvent.ErrorMessage != "" {
		t.Errorf("expected error message to be empty after successful publish, got '%s'", dbEvent.ErrorMessage)
	}
	if dbEvent.ProcessedAt == nil {
		t.Error("expected processed_at timestamp to be recorded, got nil")
	}
}
