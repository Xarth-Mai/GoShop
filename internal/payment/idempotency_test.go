package payment_test

import (
	"testing"
	"time"

	"GoShop/internal/inventory"
	"GoShop/internal/payment"
	"GoShop/internal/testutil"
	"GoShop/models"

	"gorm.io/gorm"
)

func TestPaymentIdempotency(t *testing.T) {
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "1")

	db := testutil.SetupTestDB(t)
	svc := payment.NewService(db)

	userID := uint(1)
	skuID := uint(1)
	quantity := 2
	totalAmount := 39900 * quantity // 79800

	// 辅助方法：生成一个待支付订单和预占库存
	setupPendingOrder := func(orderID string) models.Order {
		var inv models.SkuInventory
		if err := db.Where("sku_id = ?", skuID).First(&inv).Error; err != nil {
			inv = models.SkuInventory{SkuID: skuID, Available: 100}
			db.Create(&inv)
		} else {
			inv.Available = 100
			inv.Reserved = 0
			inv.Sold = 0
			db.Save(&inv)
		}

		order := models.Order{
			ID:                orderID,
			UserID:            userID,
			TotalAmount:       totalAmount,
			PayableAmount:     totalAmount,
			GoodsOriginAmount: totalAmount,
			Status:            models.OrderStatusPendingPayment,
			PayStatus:         models.PayStatusUnpaid,
			Items: []models.OrderItem{
				{
					SkuID:        skuID,
					Price:        39900,
					Quantity:     quantity,
					OriginAmount: totalAmount,
				},
			},
		}
		db.Create(&order)

		invSvc := inventory.NewService(db)
		_ = db.Transaction(func(tx *gorm.DB) error {
			return invSvc.ReserveStock(tx, orderID, userID, []inventory.ReserveItem{{SkuID: skuID, Quantity: quantity}}, time.Now().Add(10*time.Minute))
		})

		return order
	}

	// 1. 支付单重复创建幂等测试
	t.Run("CreateOrGetPaymentOrder_Idempotency", func(t *testing.T) {
		order := setupPendingOrder("ORDER-CREATE-PAY-01")

		// 第一次创建支付单
		res1, err := svc.CreateOrGetPaymentOrder(userID, order.ID)
		if err != nil {
			t.Fatalf("first CreateOrGetPaymentOrder failed: %v", err)
		}

		// 第二次重复创建
		res2, err := svc.CreateOrGetPaymentOrder(userID, order.ID)
		if err != nil {
			t.Fatalf("second CreateOrGetPaymentOrder failed: %v", err)
		}

		// 验证返回的支付单号和金额一致
		if res1.PaymentOrderID != res2.PaymentOrderID {
			t.Errorf("expected same payment order ID, got %s and %s", res1.PaymentOrderID, res2.PaymentOrderID)
		}
		if res1.Amount != res2.Amount {
			t.Errorf("expected same amount, got %d and %d", res1.Amount, res2.Amount)
		}

		// 验证表中仅有一条对应的 PaymentOrder
		var count int64
		db.Model(&models.PaymentOrder{}).Where("order_id = ?", order.ID).Count(&count)
		if count != 1 {
			t.Errorf("expected exactly 1 payment order in database, got %d", count)
		}
	})

	// 2. 模拟三方重复回调幂等去重测试
	t.Run("HandleMockCallback_DuplicateEventIdempotency", func(t *testing.T) {
		order := setupPendingOrder("ORDER-CALLBACK-PAY-02")
		paymentOrder, err := payment.CreateMockPaymentOrder(db, order)
		if err != nil {
			t.Fatalf("failed to create mock payment order: %v", err)
		}

		eventID := "event-idempotency-cb-1001"
		req := payment.MockCallbackRequest{
			PaymentOrderID: paymentOrder.ID,
			OrderID:        order.ID,
			Amount:         paymentOrder.Amount,
			EventID:        eventID,
			Status:         "paid",
		}

		// 第一次发送回调
		ret1, err := svc.HandleMockCallback(req)
		if err != nil {
			t.Fatalf("first callback failed: %v", err)
		}

		// 第二次发送相同 EventID 的回调
		ret2, err := svc.HandleMockCallback(req)
		if err != nil {
			t.Fatalf("second callback failed: %v", err)
		}

		if ret1 != order.ID || ret2 != order.ID {
			t.Errorf("expected returned order ID to be %s, got ret1: %s, ret2: %s", order.ID, ret1, ret2)
		}

		// 确保只产生了一条 Transaction 交易记录
		var txCount int64
		db.Model(&models.PaymentTransaction{}).Where("channel_event_id = ?", eventID).Count(&txCount)
		if txCount != 1 {
			t.Errorf("expected exactly 1 payment transaction, got %d", txCount)
		}
	})
}
