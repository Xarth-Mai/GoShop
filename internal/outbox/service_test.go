package outbox

import (
	"context"
	"testing"

	"GoShop/core"
	"GoShop/internal/testutil"
	"GoShop/models"

	"gorm.io/gorm"
)

func TestPublishIdempotent(t *testing.T) {
	db := testutil.SetupTestDB(t)
	ctx := core.ContextWithRequestID(context.Background(), "rid-outbox-save")
	for i := 0; i < 2; i++ {
		if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			return Publish(tx, "order", "ORDER-OUTBOX-1", "OrderCreated", map[string]interface{}{
				"orderId": "ORDER-OUTBOX-1",
			})
		}); err != nil {
			t.Fatalf("publish failed: %v", err)
		}
	}

	var count int64
	if err := db.Model(&models.OutboxEvent{}).Where("event_type = ? AND aggregate_id = ?", "OrderCreated", "ORDER-OUTBOX-1").Count(&count).Error; err != nil {
		t.Fatalf("count outbox events: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected idempotent single event, got %d", count)
	}

	var event models.OutboxEvent
	if err := db.First(&event, "event_type = ? AND aggregate_id = ?", "OrderCreated", "ORDER-OUTBOX-1").Error; err != nil {
		t.Fatalf("load outbox event: %v", err)
	}
	if event.RequestID != "rid-outbox-save" {
		t.Fatalf("expected request_id to be saved, got %q", event.RequestID)
	}
}
