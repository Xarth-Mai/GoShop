package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"GoShop/core"
	"GoShop/internal/testutil"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

func TestAdminGetRefunds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	if err := db.AutoMigrate(&models.User{}, &models.AfterSaleOrder{}, &models.AfterSaleItem{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	user := models.User{Username: "buyer", Email: "buyer@example.com", Status: 1}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	refund := models.AfterSaleOrder{
		ID:          "AS-1",
		OrderID:     "ORDER-1",
		UserID:      user.ID,
		Type:        1,
		Status:      models.AfterSaleStatusApplying,
		Reason:      "need refund",
		ApplyAmount: 100,
		Items: []models.AfterSaleItem{{
			OrderItemID:         1,
			SkuID:               2,
			Quantity:            1,
			MaxRefundableAmount: 100,
			ApplyAmount:         100,
		}},
	}
	if err := db.Create(&refund).Error; err != nil {
		t.Fatalf("seed refund: %v", err)
	}
	if err := db.Create(&models.AfterSaleOrder{
		ID:          "AS-2",
		OrderID:     "ORDER-2",
		UserID:      user.ID,
		Type:        1,
		Status:      models.AfterSaleStatusRejected,
		Reason:      "old refund",
		ApplyAmount: 50,
	}).Error; err != nil {
		t.Fatalf("seed rejected refund: %v", err)
	}

	r := gin.New()
	r.GET("/api/admin/refunds", AdminGetRefunds)

	req, _ := http.NewRequest("GET", "/api/admin/refunds", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Total int64                 `json:"total"`
		Data  []adminRefundResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Total != 1 || len(resp.Data) != 1 || resp.Data[0].ID != "AS-1" || resp.Data[0].Username != "buyer" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if len(resp.Data[0].Items) != 1 {
		t.Fatalf("expected refund items")
	}

	req, _ = http.NewRequest("GET", "/api/admin/refunds?status=bad", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}
}
