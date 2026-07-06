package aftersale

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"GoShop/internal/inventory"
	"GoShop/internal/testutil"
	"GoShop/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupPaidOrder(t *testing.T, db *gorm.DB, orderID string, quantity int) models.Order {
	t.Helper()

	userID := uint(1)
	skuID := uint(1)
	price := 39900
	total := price * quantity

	var inv models.SkuInventory
	if err := db.Where("sku_id = ?", skuID).First(&inv).Error; err != nil {
		inv = models.SkuInventory{SkuID: skuID, Available: 100}
		if err := db.Create(&inv).Error; err != nil {
			t.Fatalf("create inventory: %v", err)
		}
	} else {
		inv.Available = 100
		inv.Reserved = 0
		inv.Sold = 0
		if err := db.Save(&inv).Error; err != nil {
			t.Fatalf("reset inventory: %v", err)
		}
	}

	order := models.Order{
		ID:                orderID,
		UserID:            userID,
		TotalAmount:       total,
		PayableAmount:     total,
		GoodsOriginAmount: total,
		Status:            models.OrderStatusPaid,
		PayStatus:         models.PayStatusPaid,
		AfterSaleStatus:   models.AfterSaleStatusNone,
		ReceiverName:      "Test User",
		ReceiverPhone:     "13800138000",
		ReceiverAddr:      "Test Address",
		Items: []models.OrderItem{{
			SkuID:         skuID,
			Price:         price,
			Quantity:      quantity,
			OriginAmount:  total,
			PayableAmount: total,
		}},
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	if err := db.Preload("Items").First(&order, "id = ?", orderID).Error; err != nil {
		t.Fatalf("reload order: %v", err)
	}

	invSvc := inventory.NewService(db)
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := invSvc.ReserveStock(tx, orderID, userID, []inventory.ReserveItem{{SkuID: skuID, Quantity: quantity}}, time.Now().Add(10*time.Minute)); err != nil {
			return err
		}
		return invSvc.ConfirmOrderReservations(tx, orderID)
	}); err != nil {
		t.Fatalf("reserve and confirm stock: %v", err)
	}

	return order
}

func requireRefundSucceededPayload(t *testing.T, db *gorm.DB, orderID string, wantAmount int, wantItems []refundSucceededItem) {
	t.Helper()

	var event models.OutboxEvent
	if err := db.First(&event, "event_type = ? AND aggregate_type = ?", "RefundSucceeded", "refund").Error; err != nil {
		t.Fatalf("expected RefundSucceeded outbox event: %v", err)
	}
	var payload struct {
		RefundID    string                `json:"refundId"`
		AfterSaleID string                `json:"afterSaleId"`
		OrderID     string                `json:"orderId"`
		Amount      int                   `json:"amount"`
		Items       []refundSucceededItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(event.Payload), &payload); err != nil {
		t.Fatalf("decode RefundSucceeded payload: %v", err)
	}
	if payload.RefundID == "" || payload.AfterSaleID == "" || payload.OrderID != orderID || payload.Amount != wantAmount {
		t.Fatalf("unexpected RefundSucceeded payload: %+v", payload)
	}
	if len(payload.Items) != len(wantItems) {
		t.Fatalf("expected %d payload items, got %d: %+v", len(wantItems), len(payload.Items), payload.Items)
	}
	for i := range wantItems {
		if payload.Items[i] != wantItems[i] {
			t.Fatalf("unexpected payload item %d: got %+v want %+v", i, payload.Items[i], wantItems[i])
		}
	}
}

func allowAnotherRefundApply(t *testing.T, db *gorm.DB, orderID string) {
	t.Helper()
	if err := db.Model(&models.Order{}).Where("id = ?", orderID).Updates(map[string]interface{}{
		"status":            models.OrderStatusPaid,
		"pay_status":        models.PayStatusPartialRefunded,
		"after_sale_status": models.AfterSaleStatusNone,
	}).Error; err != nil {
		t.Fatalf("reset order refund state: %v", err)
	}
}

func TestAfterSalePartialRefund(t *testing.T) {
	db := testutil.SetupTestDB(t)
	svc := NewService(db)
	order := setupPaidOrder(t, db, "ORDER-AFTERSALE-PARTIAL", 2)
	item := order.Items[0]

	if err := svc.ApplyRefund(order.UserID, order.ID, ApplyRequest{
		RefundReason: "partial refund",
		Items:        []ApplyItem{{OrderItemID: item.ID, Quantity: 1}},
	}); err != nil {
		t.Fatalf("ApplyRefund failed: %v", err)
	}
	if err := svc.AuditRefund(order.ID, AuditRequest{Action: "approve"}); err != nil {
		t.Fatalf("AuditRefund approve failed: %v", err)
	}
	if err := svc.AuditRefund(order.ID, AuditRequest{Action: "approve"}); err != nil {
		t.Fatalf("duplicate AuditRefund approve should be idempotent: %v", err)
	}

	var updatedOrder models.Order
	if err := db.First(&updatedOrder, "id = ?", order.ID).Error; err != nil {
		t.Fatalf("query order: %v", err)
	}
	if updatedOrder.Status != models.OrderStatusPaid || updatedOrder.PayStatus != models.PayStatusPaid || updatedOrder.AfterSaleStatus != models.AfterSaleStatusNone {
		t.Fatalf("expected order unchanged until aftersale events are consumed, got status=%d pay=%d aftersale=%d", updatedOrder.Status, updatedOrder.PayStatus, updatedOrder.AfterSaleStatus)
	}

	var updatedItem models.OrderItem
	if err := db.First(&updatedItem, "id = ?", item.ID).Error; err != nil {
		t.Fatalf("query item: %v", err)
	}
	if updatedItem.RefundedAmount != 0 {
		t.Fatalf("approve should not synchronously update order item refunded amount, got %d", updatedItem.RefundedAmount)
	}

	var inv models.SkuInventory
	if err := db.First(&inv, "sku_id = ?", item.SkuID).Error; err != nil {
		t.Fatalf("query inventory: %v", err)
	}
	if inv.Sold != 2 || inv.Available != 98 {
		t.Fatalf("approve should not synchronously restock inventory, got sold=%d available=%d", inv.Sold, inv.Available)
	}
	requireRefundSucceededPayload(t, db, order.ID, item.PayableAmount/2, []refundSucceededItem{{
		OrderItemID: item.ID,
		SkuID:       item.SkuID,
		Quantity:    1,
		Amount:      item.PayableAmount / 2,
	}})

	var refundCount int64
	if err := db.Model(&models.RefundOrder{}).Where("order_id = ?", order.ID).Count(&refundCount).Error; err != nil {
		t.Fatalf("count refunds: %v", err)
	}
	if refundCount != 1 {
		t.Fatalf("duplicate approve should not create another refund, got %d", refundCount)
	}
}

func TestApplyRefund_DuplicateApplyingReturnsExisting(t *testing.T) {
	db := testutil.SetupTestDB(t)
	svc := NewService(db)
	order := setupPaidOrder(t, db, "ORDER-AFTERSALE-DUP-APPLY", 1)

	req := ApplyRequest{RefundReason: "duplicate apply"}
	if err := svc.ApplyRefund(order.UserID, order.ID, req); err != nil {
		t.Fatalf("first ApplyRefund failed: %v", err)
	}
	if err := svc.ApplyRefund(order.UserID, order.ID, req); err != nil {
		t.Fatalf("duplicate ApplyRefund should return existing applying request: %v", err)
	}

	var count int64
	if err := db.Model(&models.AfterSaleOrder{}).Where("order_id = ? AND user_id = ? AND status = ?", order.ID, order.UserID, models.AfterSaleStatusApplying).Count(&count).Error; err != nil {
		t.Fatalf("count aftersales: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one applying aftersale, got %d", count)
	}

	if err := db.Model(&models.OutboxEvent{}).Where("aggregate_type = ? AND event_type = ?", "aftersale", "AfterSaleApplied").Count(&count).Error; err != nil {
		t.Fatalf("count aftersale applied events: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one AfterSaleApplied event, got %d", count)
	}
}

func TestAfterSaleFullRefundAndReject(t *testing.T) {
	db := testutil.SetupTestDB(t)
	svc := NewService(db)

	fullOrder := setupPaidOrder(t, db, "ORDER-AFTERSALE-FULL", 1)
	if err := svc.ApplyRefund(fullOrder.UserID, fullOrder.ID, ApplyRequest{RefundReason: "full refund"}); err != nil {
		t.Fatalf("ApplyRefund full failed: %v", err)
	}
	if err := svc.AuditRefund(fullOrder.ID, AuditRequest{Action: "approve"}); err != nil {
		t.Fatalf("AuditRefund full approve failed: %v", err)
	}
	var refunded models.Order
	if err := db.First(&refunded, "id = ?", fullOrder.ID).Error; err != nil {
		t.Fatalf("query full order: %v", err)
	}
	if refunded.Status != models.OrderStatusPaid || refunded.PayStatus != models.PayStatusPaid {
		t.Fatalf("approve should leave order for refund consumer, got status=%d pay=%d", refunded.Status, refunded.PayStatus)
	}
	var fullAfterSale models.AfterSaleOrder
	if err := db.First(&fullAfterSale, "order_id = ?", fullOrder.ID).Error; err != nil {
		t.Fatalf("query full aftersale: %v", err)
	}
	if fullAfterSale.Status != models.AfterSaleStatusRefunded || fullAfterSale.ApprovedAmount != fullOrder.PayableAmount {
		t.Fatalf("expected local aftersale refunded, got status=%d amount=%d", fullAfterSale.Status, fullAfterSale.ApprovedAmount)
	}

	rejectOrder := setupPaidOrder(t, db, "ORDER-AFTERSALE-REJECT", 1)
	if err := svc.ApplyRefund(rejectOrder.UserID, rejectOrder.ID, ApplyRequest{RefundReason: "reject refund"}); err != nil {
		t.Fatalf("ApplyRefund reject failed: %v", err)
	}
	if err := svc.AuditRefund(rejectOrder.ID, AuditRequest{Action: "reject"}); err != nil {
		t.Fatalf("AuditRefund reject failed: %v", err)
	}
	var rejected models.Order
	if err := db.First(&rejected, "id = ?", rejectOrder.ID).Error; err != nil {
		t.Fatalf("query reject order: %v", err)
	}
	if rejected.Status != models.OrderStatusPaid || rejected.AfterSaleStatus != models.AfterSaleStatusNone {
		t.Fatalf("reject should leave order for rejected-event consumer, got status=%d aftersale=%d", rejected.Status, rejected.AfterSaleStatus)
	}
	var rejectedAfterSale models.AfterSaleOrder
	if err := db.First(&rejectedAfterSale, "order_id = ?", rejectOrder.ID).Error; err != nil {
		t.Fatalf("query rejected aftersale: %v", err)
	}
	if rejectedAfterSale.Status != models.AfterSaleStatusRejected {
		t.Fatalf("expected local aftersale rejected, got %d", rejectedAfterSale.Status)
	}
	var rejectedEvent models.OutboxEvent
	if err := db.First(&rejectedEvent, "aggregate_id = ? AND event_type = ?", rejectedAfterSale.ID, "AfterSaleRejected").Error; err != nil {
		t.Fatalf("expected AfterSaleRejected outbox event: %v", err)
	}
}

func TestAfterSaleService_IsolatedDB(t *testing.T) {
	// 1. 初始化独立数据库，只做售后相关的 Table Migrate
	dbIsolated, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to open sqlite: %v", err)
	}

	err = dbIsolated.AutoMigrate(
		&models.AfterSaleOrder{},
		&models.AfterSaleItem{},
		&models.RefundOrder{},
		&models.AccountingEntry{},
		&models.OutboxEvent{},
		&models.InboxEvent{},
	)
	if err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	// 确认 orders 和 sku_inventories 表不存在
	if dbIsolated.Migrator().HasTable("orders") || dbIsolated.Migrator().HasTable("sku_inventories") {
		t.Fatal("orders and sku_inventories tables should not exist in aftersale isolated database")
	}

	var refundCompleteCalls int32
	var restockCalls int32

	// 2. 启动模拟的订单微服务 HTTP 服务监听 8105 端口，响应 refund-source, refund-apply 请求
	orderListener, err := net.Listen("tcp", "127.0.0.1:8105")
	if err != nil {
		if strings.Contains(err.Error(), "address already in use") {
			t.Skipf("127.0.0.1:8105 is already in use: %v", err)
		}
		t.Fatalf("Failed to listen on 127.0.0.1:8105: %v", err)
	}
	defer orderListener.Close()

	orderSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == "GET" && strings.Contains(r.URL.Path, "/refund-source") {
				w.WriteHeader(http.StatusOK)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"orderId":         "ORDER-AS-ISO-01",
					"userId":          1,
					"totalAmount":     39900,
					"status":          20, // Paid
					"payStatus":       20, // Paid
					"afterSaleStatus": 0,
					"items": []map[string]interface{}{
						{
							"orderItemId":        1,
							"skuId":              1,
							"quantity":           1,
							"payableAmount":      39900,
							"refundedAmount":     0,
							"refundableQuantity": 1,
							"refundableAmount":   39900,
						},
					},
				})
				return
			}
			if r.Method == "POST" && strings.Contains(r.URL.Path, "/refund-apply") {
				w.WriteHeader(http.StatusOK)
				w.Write([]byte(`{"status":"success"}`))
				return
			}
			if r.Method == "POST" && strings.Contains(r.URL.Path, "/refund-complete") {
				atomic.AddInt32(&refundCompleteCalls, 1)
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"error":"refund-complete should be async"}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}),
	}
	go orderSrv.Serve(orderListener)
	defer orderSrv.Shutdown(context.Background())

	// 3. 库存 restock 现在由 RefundSucceeded 消费者处理；这里故意返回失败，approve 也不应依赖它
	invListener, err := net.Listen("tcp", "127.0.0.1:8103")
	if err != nil {
		if strings.Contains(err.Error(), "address already in use") {
			t.Skipf("127.0.0.1:8103 is already in use: %v", err)
		}
		t.Fatalf("Failed to listen on 127.0.0.1:8103: %v", err)
	}
	defer invListener.Close()

	invSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == "POST" && strings.Contains(r.URL.Path, "/inventory/restock") {
				atomic.AddInt32(&restockCalls, 1)
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"error":"restock should be async"}`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}),
	}
	go invSrv.Serve(invListener)
	defer invSrv.Shutdown(context.Background())

	// 4. 执行售后逻辑，使用售后服务独占的 dbIsolated 连接
	svc := NewService(dbIsolated)

	// 申请售后退款
	err = svc.ApplyRefund(1, "ORDER-AS-ISO-01", ApplyRequest{
		RefundReason: "isolated test refund",
	})
	if err != nil {
		t.Fatalf("ApplyRefund isolated failed: %v", err)
	}

	// 验证售后单已落库至 dbIsolated
	var asOrder models.AfterSaleOrder
	if err := dbIsolated.First(&asOrder, "order_id = ?", "ORDER-AS-ISO-01").Error; err != nil {
		t.Fatalf("failed to query aftersale order: %v", err)
	}
	if asOrder.ApplyAmount != 39900 || asOrder.Status != models.AfterSaleStatusApplying {
		t.Errorf("unexpected aftersale order: %+v", asOrder)
	}

	// 同意售后申请
	err = svc.AuditRefund("ORDER-AS-ISO-01", AuditRequest{Action: "approve"})
	if err != nil {
		t.Fatalf("AuditRefund isolated failed: %v", err)
	}

	// 验证退款单已在 dbIsolated 落库
	var refundOrder models.RefundOrder
	if err := dbIsolated.First(&refundOrder, "order_id = ?", "ORDER-AS-ISO-01").Error; err != nil {
		t.Fatalf("failed to query refund order: %v", err)
	}
	if refundOrder.Amount != 39900 || refundOrder.Status != models.RefundStatusSuccess {
		t.Errorf("unexpected refund order: %+v", refundOrder)
	}
	completeCalls := atomic.LoadInt32(&refundCompleteCalls)
	restockCallCount := atomic.LoadInt32(&restockCalls)
	if completeCalls != 0 || restockCallCount != 0 {
		t.Fatalf("approve should not call sync refund-complete/restock, got complete=%d restock=%d", completeCalls, restockCallCount)
	}
	requireRefundSucceededPayload(t, dbIsolated, "ORDER-AS-ISO-01", 39900, []refundSucceededItem{{
		OrderItemID: 1,
		SkuID:       1,
		Quantity:    1,
		Amount:      39900,
	}})
}

func TestAfterSaleRefundCapping(t *testing.T) {
	db := testutil.SetupTestDB(t)
	svc := NewService(db)
	order := setupPaidOrder(t, db, "ORDER-AFTERSALE-CAPPING", 2)
	item := order.Items[0]

	// 1. 第一笔退款：退 1 个商品 (可退 39900)
	if err := svc.ApplyRefund(order.UserID, order.ID, ApplyRequest{
		RefundReason: "cap test 1",
		Items:        []ApplyItem{{OrderItemID: item.ID, Quantity: 1}},
	}); err != nil {
		t.Fatalf("ApplyRefund 1 failed: %v", err)
	}
	if err := svc.AuditRefund(order.ID, AuditRequest{Action: "approve"}); err != nil {
		t.Fatalf("AuditRefund 1 failed: %v", err)
	}
	allowAnotherRefundApply(t, db, order.ID)

	// 2. 第二笔退款：尝试退 2 个商品 (但其实只剩 1 个可退)
	err := svc.ApplyRefund(order.UserID, order.ID, ApplyRequest{
		RefundReason: "cap test 2",
		Items:        []ApplyItem{{OrderItemID: item.ID, Quantity: 2}},
	})
	if err == nil {
		t.Fatalf("expected error when refund quantity exceeds remaining")
	}

	// 3. 正常申请第 2 个商品退款 (可退剩余 39900)
	if err := svc.ApplyRefund(order.UserID, order.ID, ApplyRequest{
		RefundReason: "cap test 3",
		Items:        []ApplyItem{{OrderItemID: item.ID, Quantity: 1}},
	}); err != nil {
		t.Fatalf("ApplyRefund 2 failed: %v", err)
	}
	if err := svc.AuditRefund(order.ID, AuditRequest{Action: "approve"}); err != nil {
		t.Fatalf("AuditRefund 2 failed: %v", err)
	}
	allowAnotherRefundApply(t, db, order.ID)

	// 4. 第三次申请：已无剩余可退金额
	err = svc.ApplyRefund(order.UserID, order.ID, ApplyRequest{
		RefundReason: "cap test 4",
		Items:        []ApplyItem{{OrderItemID: item.ID, Quantity: 1}},
	})
	if err == nil {
		t.Fatalf("expected error when applying refund for fully refunded order line")
	}
}
