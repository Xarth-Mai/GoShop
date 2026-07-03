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

func TestGetCouponsReturnsClaimedState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db

	db.Exec("DELETE FROM user_coupons")
	db.Exec("DELETE FROM coupons")

	now := time.Now()
	coupons := []models.Coupon{
		{ID: 101, Name: "claimed", Type: 3, Value: 100, PerUserLimit: 1, StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour)},
		{ID: 102, Name: "open", Type: 3, Value: 100, PerUserLimit: 1, StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour)},
	}
	if err := db.Create(&coupons).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.UserCoupon{UserID: 7, CouponID: 101, Status: models.UserCouponStatusAvailable}).Error; err != nil {
		t.Fatal(err)
	}

	token, err := core.GenerateToken(7, "buyer", time.Hour, "access")
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.GET("/api/coupons", GetCoupons)

	req := httptest.NewRequest(http.MethodGet, "/api/coupons", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}

	claimed := decodeClaimedCoupons(t, resp.Body.Bytes())
	if !claimed[101] {
		t.Fatalf("expected coupon 101 claimed, got %#v", claimed)
	}
	if claimed[102] {
		t.Fatalf("expected coupon 102 unclaimed, got %#v", claimed)
	}

	resp = httptest.NewRecorder()
	r.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/coupons", nil))
	claimed = decodeClaimedCoupons(t, resp.Body.Bytes())
	if claimed[101] || claimed[102] {
		t.Fatalf("expected anonymous coupons unclaimed, got %#v", claimed)
	}
}

func decodeClaimedCoupons(t *testing.T, body []byte) map[uint]bool {
	t.Helper()

	var coupons []struct {
		ID      uint `json:"id"`
		Claimed bool `json:"claimed"`
	}
	if err := json.Unmarshal(body, &coupons); err != nil {
		t.Fatal(err)
	}

	claimed := make(map[uint]bool, len(coupons))
	for _, coupon := range coupons {
		claimed[coupon.ID] = coupon.Claimed
	}
	return claimed
}
