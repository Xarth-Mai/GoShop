package inventory

import (
	"testing"
	"time"

	"GoShop/internal/testutil"
	"GoShop/models"

	"gorm.io/gorm"
)

func mustRestockSource(t *testing.T, refundID, afterSaleID string) string {
	t.Helper()
	sourceID, err := RestockSourceID(refundID, afterSaleID)
	if err != nil {
		t.Fatalf("RestockSourceID: %v", err)
	}
	return sourceID
}

func TestInventoryService(t *testing.T) {
	db := testutil.SetupTestDB(t)
	svc := NewService(db)

	userID := uint(1)
	orderID := "TEST-ORDER-1001"
	skuID := uint(1) // SeedServiceData 中 SKU 1 初始库存为 87

	t.Run("ReserveStock_Success", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		items := []ReserveItem{
			{SkuID: skuID, Quantity: 5},
		}
		expireAt := time.Now().Add(10 * time.Minute)

		err := svc.ReserveStock(tx, orderID, userID, items, expireAt)
		if err != nil {
			t.Fatalf("ReserveStock failed: %v", err)
		}

		// 验证库存表
		var inv models.SkuInventory
		if err := tx.First(&inv, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("failed to query inventory: %v", err)
		}
		if inv.Available != 82 { // 87 - 5
			t.Errorf("expected available 82, got %d", inv.Available)
		}
		if inv.Reserved != 5 {
			t.Errorf("expected reserved 5, got %d", inv.Reserved)
		}

		// 验证预占记录
		var rsv models.InventoryReservation
		rsvID := ReservationID(orderID, skuID)
		if err := tx.First(&rsv, "id = ?", rsvID).Error; err != nil {
			t.Fatalf("failed to query reservation: %v", err)
		}
		if rsv.Quantity != 5 {
			t.Errorf("expected quantity 5, got %d", rsv.Quantity)
		}
		if rsv.Status != models.ReservationStatusReserved {
			t.Errorf("expected status %d, got %d", models.ReservationStatusReserved, rsv.Status)
		}

		// 验证 Journal
		var journals []models.InventoryJournal
		if err := tx.Where("order_id = ? AND change_type = ?", orderID, "RESERVE").Find(&journals).Error; err != nil {
			t.Fatalf("failed to query journal: %v", err)
		}
		if len(journals) != 1 {
			t.Errorf("expected 1 reserve journal, got %d", len(journals))
		}
		if journals[0].Quantity != 5 {
			t.Errorf("expected journal quantity 5, got %d", journals[0].Quantity)
		}

		tx.Commit()
	})

	t.Run("ReserveStock_Insufficient", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		// 试图预占 100 件（当前只剩 82 件，因为上一段测试已经 commit 扣减了 5 件）
		items := []ReserveItem{
			{SkuID: skuID, Quantity: 100},
		}
		expireAt := time.Now().Add(10 * time.Minute)

		err := svc.ReserveStock(tx, "TEST-ORDER-1002", userID, items, expireAt)
		if err == nil {
			t.Fatalf("expected error due to insufficient stock")
		}
	})

	t.Run("ConfirmOrderReservations", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		// 对已预占的订单 "TEST-ORDER-1001" 进行确认扣减
		err := svc.ConfirmOrderReservations(tx, orderID)
		if err != nil {
			t.Fatalf("ConfirmOrderReservations failed: %v", err)
		}

		// 验证库存表
		var inv models.SkuInventory
		if err := tx.First(&inv, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("failed to query inventory: %v", err)
		}
		if inv.Reserved != 0 { // 5 -> 0
			t.Errorf("expected reserved 0, got %d", inv.Reserved)
		}
		if inv.Sold != 5 { // 0 -> 5
			t.Errorf("expected sold 5, got %d", inv.Sold)
		}

		// 验证预占记录状态
		var rsv models.InventoryReservation
		rsvID := ReservationID(orderID, skuID)
		if err := tx.First(&rsv, "id = ?", rsvID).Error; err != nil {
			t.Fatalf("failed to query reservation: %v", err)
		}
		if rsv.Status != models.ReservationStatusConfirmed {
			t.Errorf("expected status %d, got %d", models.ReservationStatusConfirmed, rsv.Status)
		}

		tx.Commit()
	})

	t.Run("ReleaseOrderReservations", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		// 先为新订单预占库存
		newOrderID := "TEST-ORDER-1003"
		items := []ReserveItem{
			{SkuID: skuID, Quantity: 10},
		}
		expireAt := time.Now().Add(10 * time.Minute)
		err := svc.ReserveStock(tx, newOrderID, userID, items, expireAt)
		if err != nil {
			t.Fatalf("ReserveStock failed: %v", err)
		}

		// 释放预占
		err = svc.ReleaseOrderReservations(tx, newOrderID)
		if err != nil {
			t.Fatalf("ReleaseOrderReservations failed: %v", err)
		}

		// 验证库存：Available 应该加回 10
		var inv models.SkuInventory
		if err := tx.First(&inv, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("failed to query inventory: %v", err)
		}
		// Sku 初始 87，第一个测试扣 5 (剩 82) 并 commit，第三个测试确认扣减（Available 依然是 82，Sold=5, Reserved=0）。
		// 第四个测试这里：预占 10（Available 变为 72，Reserved=10），释放后（Available 变回 82，Reserved=0）。
		if inv.Available != 82 {
			t.Errorf("expected available 82 after release, got %d", inv.Available)
		}
		if inv.Reserved != 0 {
			t.Errorf("expected reserved 0 after release, got %d", inv.Reserved)
		}

		// 验证预占记录状态为 Released
		var rsv models.InventoryReservation
		rsvID := ReservationID(newOrderID, skuID)
		if err := tx.First(&rsv, "id = ?", rsvID).Error; err != nil {
			t.Fatalf("failed to query reservation: %v", err)
		}
		if rsv.Status != models.ReservationStatusReleased {
			t.Errorf("expected status %d, got %d", models.ReservationStatusReleased, rsv.Status)
		}

		tx.Commit()
	})

	t.Run("ReserveStock_IdempotentForSameOrder", func(t *testing.T) {
		newOrderID := "TEST-ORDER-1004"
		expireAt := time.Now().Add(10 * time.Minute)
		items := []ReserveItem{{SkuID: skuID, Quantity: 3}}

		if err := db.Transaction(func(tx *gorm.DB) error {
			return svc.ReserveStock(tx, newOrderID, userID, items, expireAt)
		}); err != nil {
			t.Fatalf("first ReserveStock failed: %v", err)
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			return svc.ReserveStock(tx, newOrderID, userID, items, expireAt)
		}); err != nil {
			t.Fatalf("second ReserveStock should be idempotent, got: %v", err)
		}

		var journals int64
		if err := db.Model(&models.InventoryJournal{}).Where("order_id = ? AND change_type = ?", newOrderID, "RESERVE").Count(&journals).Error; err != nil {
			t.Fatalf("failed to count reserve journals: %v", err)
		}
		if journals != 1 {
			t.Fatalf("expected one reserve journal after idempotent retry, got %d", journals)
		}
	})

	t.Run("RestockItemsForOrder_Partial", func(t *testing.T) {
		var before models.SkuInventory
		if err := db.First(&before, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("failed to query inventory before restock: %v", err)
		}
		if before.Sold < 2 {
			t.Fatalf("test setup expected at least 2 sold inventory, got %d", before.Sold)
		}

		if err := db.Transaction(func(tx *gorm.DB) error {
			return svc.RestockItemsForOrder(tx, "TEST-ORDER-1001", mustRestockSource(t, "RF-TEST-ORDER-1001", ""), []RestockItem{{SkuID: skuID, Quantity: 2}})
		}); err != nil {
			t.Fatalf("RestockItemsForOrder failed: %v", err)
		}

		var after models.SkuInventory
		if err := db.First(&after, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("failed to query inventory after restock: %v", err)
		}
		if after.Sold != before.Sold-2 || after.Available != before.Available+2 {
			t.Fatalf("expected sold -2 and available +2, before=%+v after=%+v", before, after)
		}
	})

	t.Run("RestockItemsForOrder_IdempotentByRefundID", func(t *testing.T) {
		restockOrderID := "TEST-ORDER-RESTOCK-IDEMPOTENT"
		refundSource := mustRestockSource(t, "RF-RESTOCK-IDEMPOTENT", "")

		if err := db.Model(&models.SkuInventory{}).Where("sku_id = ?", skuID).Updates(map[string]interface{}{
			"available": 50,
			"reserved":  0,
			"sold":      5,
		}).Error; err != nil {
			t.Fatalf("reset inventory: %v", err)
		}

		for i := 0; i < 2; i++ {
			if err := db.Transaction(func(tx *gorm.DB) error {
				return svc.RestockItemsForOrder(tx, restockOrderID, refundSource, []RestockItem{{SkuID: skuID, Quantity: 2}})
			}); err != nil {
				t.Fatalf("restock attempt %d failed: %v", i+1, err)
			}
		}

		var inv models.SkuInventory
		if err := db.First(&inv, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("query inventory: %v", err)
		}
		if inv.Sold != 3 || inv.Available != 52 {
			t.Fatalf("expected one restock only, got sold=%d available=%d", inv.Sold, inv.Available)
		}

		var credentials int64
		if err := db.Model(&models.InventoryRestockCredential{}).Where("source_id = ? AND sku_id = ?", refundSource, skuID).Count(&credentials).Error; err != nil {
			t.Fatalf("count restock credentials: %v", err)
		}
		if credentials != 1 {
			t.Fatalf("expected one restock credential, got %d", credentials)
		}

		var journals int64
		if err := db.Model(&models.InventoryJournal{}).Where("order_id = ? AND change_type = ?", restockOrderID, "REFUND_RESTOCK").Count(&journals).Error; err != nil {
			t.Fatalf("count journals: %v", err)
		}
		if journals != 1 {
			t.Fatalf("expected one restock journal, got %d", journals)
		}
	})

	t.Run("RestockItemsForOrder_CoalescesDuplicateSKU", func(t *testing.T) {
		restockOrderID := "TEST-ORDER-RESTOCK-COALESCE"
		refundSource := mustRestockSource(t, "RF-RESTOCK-COALESCE", "")

		if err := db.Model(&models.SkuInventory{}).Where("sku_id = ?", skuID).Updates(map[string]interface{}{
			"available": 60,
			"reserved":  0,
			"sold":      7,
		}).Error; err != nil {
			t.Fatalf("reset inventory: %v", err)
		}

		items := []RestockItem{{SkuID: skuID, Quantity: 2}, {SkuID: skuID, Quantity: 3}}
		for i := 0; i < 2; i++ {
			if err := db.Transaction(func(tx *gorm.DB) error {
				return svc.RestockItemsForOrder(tx, restockOrderID, refundSource, items)
			}); err != nil {
				t.Fatalf("restock attempt %d failed: %v", i+1, err)
			}
		}

		var inv models.SkuInventory
		if err := db.First(&inv, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("query inventory: %v", err)
		}
		if inv.Sold != 2 || inv.Available != 65 {
			t.Fatalf("expected summed restock once, got sold=%d available=%d", inv.Sold, inv.Available)
		}

		var credential models.InventoryRestockCredential
		if err := db.First(&credential, "source_id = ? AND sku_id = ?", refundSource, skuID).Error; err != nil {
			t.Fatalf("query restock credential: %v", err)
		}
		if credential.Quantity != 5 {
			t.Fatalf("credential quantity=%d, want 5", credential.Quantity)
		}
	})
}

func TestInventoryService_ValidationAndNonNegative(t *testing.T) {
	db := testutil.SetupTestDB(t)
	svc := NewService(db)
	skuID := uint(1)

	// 1. 负数或零预占数量测试
	t.Run("ReserveStock_RejectNegativeOrZero", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		err := svc.ReserveStock(tx, "TEST-NEG-01", 1, []ReserveItem{{SkuID: skuID, Quantity: -10}}, time.Now().Add(10*time.Minute))
		if err == nil {
			t.Error("expected error when reserving negative quantity, got nil")
		}

		err = svc.ReserveStock(tx, "TEST-NEG-02", 1, []ReserveItem{{SkuID: skuID, Quantity: 0}}, time.Now().Add(10*time.Minute))
		if err == nil {
			t.Error("expected error when reserving zero quantity, got nil")
		}
	})

	// 2. 负数或零回补数量测试
	t.Run("RestockItems_RejectNegativeOrZero", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		err := svc.RestockItemsForOrder(tx, "TEST-NEG-03", mustRestockSource(t, "RF-TEST-NEG-03", ""), []RestockItem{{SkuID: skuID, Quantity: -5}})
		if err == nil {
			t.Error("expected error when restocking negative quantity, got nil")
		}

		err = svc.RestockItemsForOrder(tx, "TEST-NEG-04", mustRestockSource(t, "RF-TEST-NEG-04", ""), []RestockItem{{SkuID: skuID, Quantity: 0}})
		if err == nil {
			t.Error("expected error when restocking zero quantity, got nil")
		}
	})

	// 3. 库存不足时（Sold 不够扣，或 Reserved 不够释放/确认）时，拒绝更新并保护非负性
	t.Run("Restock_InsufficientSold", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		// 获取当前库存信息
		var before models.SkuInventory
		if err := tx.First(&before, "sku_id = ?", skuID).Error; err != nil {
			t.Fatalf("query inventory: %v", err)
		}

		// 尝试回补超过已售的数量
		err := svc.RestockItemsForOrder(tx, "TEST-NEG-05", mustRestockSource(t, "RF-TEST-NEG-05", ""), []RestockItem{{SkuID: skuID, Quantity: before.Sold + 10}})
		if err == nil {
			t.Error("expected error when restocking more than sold quantity, got nil")
		}

		// 验证库存字段没有变为负数，且保持一致
		var after models.SkuInventory
		tx.First(&after, "sku_id = ?", skuID)
		if after.Sold < 0 || after.Available < 0 || after.Reserved < 0 {
			t.Errorf("inventory values became negative: %+v", after)
		}
		if after.Sold != before.Sold || after.Available != before.Available {
			t.Errorf("inventory changed after rejected restock: before=%+v after=%+v", before, after)
		}
	})

	t.Run("Confirm_InsufficientReserved", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()

		// 预占 2 件
		err := svc.ReserveStock(tx, "TEST-NEG-06", 1, []ReserveItem{{SkuID: skuID, Quantity: 2}}, time.Now().Add(10*time.Minute))
		if err != nil {
			t.Fatalf("ReserveStock: %v", err)
		}

		// 手动修改数据库中的预占记录数量，使其大于目前已 reserved 的值
		reservationID := ReservationID("TEST-NEG-06", skuID)
		if err := tx.Model(&models.InventoryReservation{}).Where("id = ?", reservationID).Update("quantity", 100).Error; err != nil {
			t.Fatalf("failed to update reservation: %v", err)
		}

		// 确认扣减应该失败，因为 reserved 只有 2，无法扣除 100
		err = svc.ConfirmOrderReservations(tx, "TEST-NEG-06")
		if err == nil {
			t.Error("expected error when confirming more than reserved quantity, got nil")
		}

		// 验证库存字段保持非负
		var after models.SkuInventory
		tx.First(&after, "sku_id = ?", skuID)
		if after.Sold < 0 || after.Available < 0 || after.Reserved < 0 {
			t.Errorf("inventory values became negative after failed confirm: %+v", after)
		}
	})
}
