package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"GoShop/core"
	"GoShop/internal/testutil"

	"github.com/gin-gonic/gin"
)

func TestAdminSkuValidationFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db

	r := gin.New()
	r.POST("/api/admin/products/:id/skus", AdminAddSku)

	req, _ := http.NewRequest("POST", "/api/admin/products/1/skus", bytes.NewBufferString(`{
		"title": "Broken",
		"specs": "{bad json",
		"price": 100,
		"stock": 0
	}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid specs, got %d: %s", w.Code, w.Body.String())
	}

	req, _ = http.NewRequest("POST", "/api/admin/products/1/skus", bytes.NewBufferString(`{
		"title": "",
		"specs": "{}",
		"price": 0,
		"stock": -1
	}`))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid sku fields, got %d: %s", w.Code, w.Body.String())
	}
}
