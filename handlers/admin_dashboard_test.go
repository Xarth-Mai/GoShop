package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"GoShop/core"
	"GoShop/internal/testutil"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

func TestAdminGetDashboardStatsPaidRevenue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db

	if err := db.Exec("DELETE FROM order_items").Error; err != nil {
		t.Fatalf("clear order_items: %v", err)
	}
	if err := db.Exec("DELETE FROM orders").Error; err != nil {
		t.Fatalf("clear orders: %v", err)
	}

	now := time.Now()
	orders := []models.Order{
		{ID: "PAID", UserID: 1, Status: models.OrderStatusPaid, PayableAmount: 100, TotalAmount: 999, CreatedAt: now},
		{ID: "SHIPPED", UserID: 1, Status: models.OrderStatusShipped, PayableAmount: 0, TotalAmount: 200, CreatedAt: now},
		{ID: "DONE", UserID: 1, Status: models.OrderStatusCompleted, PayableAmount: 300, TotalAmount: 999, CreatedAt: now},
		{ID: "PENDING", UserID: 1, Status: models.OrderStatusPendingPayment, PayableAmount: 400, TotalAmount: 400, CreatedAt: now},
		{ID: "CANCELED", UserID: 1, Status: models.OrderStatusCanceled, PayableAmount: 500, TotalAmount: 500, CreatedAt: now},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatalf("create orders: %v", err)
	}

	r := gin.New()
	r.GET("/api/admin/dashboard/stats", AdminGetDashboardStats)

	req, _ := http.NewRequest("GET", "/api/admin/dashboard/stats", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		OrdersCount     int64 `json:"ordersCount"`
		PaidOrdersCount int64 `json:"paidOrdersCount"`
		TotalRevenue    int64 `json:"totalRevenue"`
		TodayRevenue    int64 `json:"todayRevenue"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse response: %v", err)
	}
	if resp.OrdersCount != 5 {
		t.Fatalf("ordersCount=%d, want 5", resp.OrdersCount)
	}
	if resp.PaidOrdersCount != 3 {
		t.Fatalf("paidOrdersCount=%d, want 3", resp.PaidOrdersCount)
	}
	if resp.TotalRevenue != 600 {
		t.Fatalf("totalRevenue=%d, want 600", resp.TotalRevenue)
	}
	if resp.TodayRevenue != 600 {
		t.Fatalf("todayRevenue=%d, want 600", resp.TodayRevenue)
	}
}
