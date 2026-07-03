package handlers

import (
	"errors"
	"testing"
)

func TestCreateOrderUserMessage(t *testing.T) {
	got := createOrderUserMessage(errors.New("预占库存失败: internal call failed: SKU 10 库存不足，仅剩 0 件"))
	if got != "商品库存不足，请调整购买数量" {
		t.Fatalf("expected friendly stock message, got %q", got)
	}

	got = createOrderUserMessage(errors.New("create order: pq: relation orders does not exist"))
	if got != "订单创建失败，请稍后重试" {
		t.Fatalf("expected generic message, got %q", got)
	}
}
