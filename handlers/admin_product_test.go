package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"GoShop/core"
	"GoShop/internal/testutil"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

func TestAdminCreateProductWithSku(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	oldRedis := core.RedisClient
	core.RedisClient = nil
	t.Cleanup(func() { core.RedisClient = oldRedis })
	if err := db.AutoMigrate(&models.Category{}, &models.Spu{}, &models.Sku{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	r := gin.New()
	r.POST("/api/admin/products", AdminCreateProduct)

	var beforeSpu, beforeSku int64
	db.Model(&models.Spu{}).Count(&beforeSpu)
	db.Model(&models.Sku{}).Count(&beforeSku)

	req, _ := http.NewRequest("POST", "/api/admin/products", bytes.NewBufferString(`{
		"categoryId": 1,
		"name": "Test Phone",
		"isSeckill": true,
		"images": "[]",
		"skus": [{"title": "默认规格", "specs": "{\"规格\":\"默认\"}", "price": 100, "stock": 3}]
	}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var spuCount, skuCount int64
	db.Model(&models.Spu{}).Count(&spuCount)
	db.Model(&models.Sku{}).Count(&skuCount)
	if spuCount != beforeSpu+1 || skuCount != beforeSku+1 {
		t.Fatalf("expected one new spu and sku, got spu=%d->%d sku=%d->%d", beforeSpu, spuCount, beforeSku, skuCount)
	}
	var spu models.Spu
	if err := db.Order("id desc").First(&spu).Error; err != nil {
		t.Fatalf("load created spu: %v", err)
	}
	if !spu.IsSeckill {
		t.Fatal("expected admin-created product to persist seckill flag")
	}
}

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
