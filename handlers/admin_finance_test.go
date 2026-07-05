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

func TestAdminGetReconciliationRecords(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "1")
	db := testutil.SetupTestDB(t)

	core.DB = db
	core.ReplicaDB = db

	err := db.AutoMigrate(&models.PaymentOrder{}, &models.RefundOrder{})
	if err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}

	baseTime := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)

	// Create test payment orders
	p1 := models.PaymentOrder{
		ID:             "PAY-1",
		OrderID:        "ORDER-1001",
		Amount:         10000,
		Status:         models.PaymentStatusPaid,
		ChannelTradeNo: "TRADE-1",
		IdempotencyKey: "idem-1",
		CreatedAt:      baseTime.AddDate(0, 0, -2), // 2 days ago
	}
	p2 := models.PaymentOrder{
		ID:             "PAY-2",
		OrderID:        "ORDER-2002",
		Amount:         20000,
		Status:         models.PaymentStatusPaid,
		ChannelTradeNo: "TRADE-2",
		IdempotencyKey: "idem-2",
		CreatedAt:      baseTime,
	}
	db.Create(&p1)
	db.Create(&p2)

	// Create test refund order
	r1 := models.RefundOrder{
		ID:              "REF-1",
		OrderID:         "ORDER-1001",
		Amount:          3000,
		Status:          models.RefundStatusSuccess,
		ChannelRefundNo: "REF-TRADE-1",
		IdempotencyKey:  "idem-ref-1",
		CreatedAt:       baseTime.AddDate(0, 0, -1), // 1 day ago
	}
	db.Create(&r1)

	r := gin.New()
	r.GET("/api/admin/finance/reconciliation", AdminGetReconciliationRecords)

	t.Run("Query all records without filters", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/admin/finance/reconciliation?page=1&pageSize=10", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status OK, got %d", w.Code)
		}

		var resp struct {
			Total         int           `json:"total"`
			Records       []ReconRecord `json:"records"`
			TotalPayments int64         `json:"totalPayments"`
			TotalRefunds  int64         `json:"totalRefunds"`
			NetRevenue    int64         `json:"netRevenue"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if resp.Total != 3 {
			t.Errorf("Expected total records 3, got %d", resp.Total)
		}
		if resp.TotalPayments != 30000 {
			t.Errorf("Expected total payments 30000, got %d", resp.TotalPayments)
		}
		if resp.TotalRefunds != 3000 {
			t.Errorf("Expected total refunds 3000, got %d", resp.TotalRefunds)
		}
		if resp.NetRevenue != 27000 {
			t.Errorf("Expected net revenue 27000, got %d", resp.NetRevenue)
		}
		// Check descending order (p2 is newest, then r1, then p1)
		if resp.Records[0].ID != "PAY-2" || resp.Records[1].ID != "REF-1" || resp.Records[2].ID != "PAY-1" {
			t.Error("Records are not in descending order of CreatedAt")
		}
	})

	t.Run("Query with order ID filter", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/admin/finance/reconciliation?orderId=1001", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		var resp struct {
			Total         int           `json:"total"`
			Records       []ReconRecord `json:"records"`
			TotalPayments int64         `json:"totalPayments"`
			TotalRefunds  int64         `json:"totalRefunds"`
		}
		json.Unmarshal(w.Body.Bytes(), &resp)

		if resp.Total != 2 {
			t.Errorf("Expected total records 2, got %d", resp.Total)
		}
		if resp.TotalPayments != 10000 {
			t.Errorf("Expected payments 10000, got %d", resp.TotalPayments)
		}
		if resp.TotalRefunds != 3000 {
			t.Errorf("Expected refunds 3000, got %d", resp.TotalRefunds)
		}
	})

	t.Run("Query with type filter payment", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/admin/finance/reconciliation?type=payment", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		var resp struct {
			Total   int           `json:"total"`
			Records []ReconRecord `json:"records"`
		}
		json.Unmarshal(w.Body.Bytes(), &resp)

		if resp.Total != 2 {
			t.Errorf("Expected total payments 2, got %d", resp.Total)
		}
		for _, rec := range resp.Records {
			if rec.Type != "payment" {
				t.Errorf("Expected record type to be payment, got %s", rec.Type)
			}
		}
	})

	t.Run("Query with date range filter", func(t *testing.T) {
		yesterday := baseTime.AddDate(0, 0, -1).Format("2006-01-02")
		req, _ := http.NewRequest("GET", "/api/admin/finance/reconciliation?startDate="+yesterday, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		var resp struct {
			Total int `json:"total"`
		}
		json.Unmarshal(w.Body.Bytes(), &resp)

		// Should match PAY-2 (today) and REF-1 (yesterday), excluding PAY-1 (2 days ago)
		if resp.Total != 2 {
			t.Errorf("Expected total records 2, got %d", resp.Total)
		}
	})
}
