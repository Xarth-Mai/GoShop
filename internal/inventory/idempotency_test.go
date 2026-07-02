package inventory_test

import (
	"testing"
	"time"

	"GoShop/internal/inventory"
	"GoShop/internal/testutil"
	"GoShop/models"

	"gorm.io/gorm"
)

func TestInventoryIdempotency(t *testing.T) {
	db := testutil.SetupTestDB(t)
	svc := inventory.NewService(db)

	userID := uint(1)
	orderID := "IDEMPOTENCY-ORD-01"
	skuID := uint(1) // Seed 里 SKU 1 初始库存为 87

	// 1. 预占幂等性测试
	t.Run("ReserveStock_Idempotency", func(t *testing.T) {
		items := []inventory.ReserveItem{{SkuID: skuID, Quantity: 3}}
		expireAt := time.Now().Add(10 * time.Minute)

		// 第一次预占
		err := db.Transaction(func(tx *gorm.DB) error {
			return svc.ReserveStock(tx, orderID, userID, items, expireAt)
		})
		if err != nil {
			t.Fatalf("first reserve failed: %v", err)
		}

		// 验证库存被正常扣减（87 - 3 = 84）
		var inv models.SkuInventory
		db.First(&inv, "sku_id = ?", skuID)
		if inv.Available != 84 {
			t.Errorf("expected available stock 84, got %d", inv.Available)
		}

		// 第二次重复预占（同一 orderID，同一 skuID）
		err = db.Transaction(func(tx *gorm.DB) error {
			return svc.ReserveStock(tx, orderID, userID, items, expireAt)
		})
		if err != nil {
			t.Fatalf("second reserve should be idempotent and succeed, got: %v", err)
		}

		// 验证库存没有被二次扣减（依然为 84）
		db.First(&inv, "sku_id = ?", skuID)
		if inv.Available != 84 {
			t.Errorf("expected available stock to remain 84, got %d", inv.Available)
		}
	})

	// 2. 释放幂等性测试
	t.Run("ReleaseOrderReservations_Idempotency", func(t *testing.T) {
		// 第一次释放库存
		err := db.Transaction(func(tx *gorm.DB) error {
			return svc.ReleaseOrderReservations(tx, orderID)
		})
		if err != nil {
			t.Fatalf("first release failed: %v", err)
		}

		// 验证可用库存回升到 87，预占变为 0
		var inv models.SkuInventory
		db.First(&inv, "sku_id = ?", skuID)
		if inv.Available != 87 || inv.Reserved != 0 {
			t.Errorf("expected available stock to recover to 87 and reserved to 0, got available: %d, reserved: %d", inv.Available, inv.Reserved)
		}

		// 第二次重复释放
		err = db.Transaction(func(tx *gorm.DB) error {
			return svc.ReleaseOrderReservations(tx, orderID)
		})
		if err != nil {
			t.Fatalf("second release should be idempotent, got err: %v", err)
		}

		// 验证可用库存没有继续无脑翻倍（依然为 87）
		db.First(&inv, "sku_id = ?", skuID)
		if inv.Available != 87 {
			t.Errorf("expected available stock to remain 87, got %d", inv.Available)
		}
	})

	// 3. 回补（退款）幂等性测试
	t.Run("RestockSoldForOrder_Idempotency", func(t *testing.T) {
		restockOrderID := "IDEMPOTENCY-ORD-02"

		// 3.1 先进行预占
		err := db.Transaction(func(tx *gorm.DB) error {
			return svc.ReserveStock(tx, restockOrderID, userID, []inventory.ReserveItem{{SkuID: skuID, Quantity: 5}}, time.Now().Add(10*time.Minute))
		})
		if err != nil {
			t.Fatalf("reserve before confirm failed: %v", err)
		}

		// 3.2 确认预占（支付成功扣减库存）
		err = db.Transaction(func(tx *gorm.DB) error {
			return svc.ConfirmOrderReservations(tx, restockOrderID)
		})
		if err != nil {
			t.Fatalf("confirm reservations failed: %v", err)
		}

		var inv models.SkuInventory
		db.First(&inv, "sku_id = ?", skuID)
		initialSold := inv.Sold
		initialAvailable := inv.Available

		// 3.3 第一次回补
		err = db.Transaction(func(tx *gorm.DB) error {
			return svc.RestockSoldForOrder(tx, restockOrderID)
		})
		if err != nil {
			t.Fatalf("first restock failed: %v", err)
		}

		// 验证库存已回补（已售减少 5，可用增加 5）
		db.First(&inv, "sku_id = ?", skuID)
		if inv.Sold != initialSold-5 || inv.Available != initialAvailable+5 {
			t.Errorf("expected sold to decrease by 5, available to increase by 5. got sold: %d, available: %d", inv.Sold, inv.Available)
		}

		// 3.4 第二次重复回补
		err = db.Transaction(func(tx *gorm.DB) error {
			return svc.RestockSoldForOrder(tx, restockOrderID)
		})
		if err != nil {
			t.Fatalf("second restock should be idempotent, got error: %v", err)
		}

		// 验证没有再次触发回补
		db.First(&inv, "sku_id = ?", skuID)
		if inv.Sold != initialSold-5 || inv.Available != initialAvailable+5 {
			t.Errorf("expected stock levels to remain unchanged after second restock. got sold: %d, available: %d", inv.Sold, inv.Available)
		}
	})
}
