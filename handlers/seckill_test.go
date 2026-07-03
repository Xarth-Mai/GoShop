package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"GoShop/core"
	"GoShop/models"

	"github.com/gin-gonic/gin"
)

func TestSeckillRequiresSkuID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core.RedisClient = nil

	r := gin.New()
	r.POST("/api/seckill", func(c *gin.Context) {
		c.Set("userId", uint(1))
		Seckill(c)
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/seckill", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected missing skuId to return 400, got %d", w.Code)
	}
}

func TestSeckillStockKeyUsesSelectedSku(t *testing.T) {
	if got := seckillStockKey(22); got != "seckill:stock:22" {
		t.Fatalf("expected sku 22 stock key, got %q", got)
	}
}

func TestSeckillProductSkuUsesCategory(t *testing.T) {
	claudePhoneLite := models.Sku{ID: 22, Spu: &models.Spu{CategoryID: seckillCategoryID}}
	if !isSeckillProductSku(claudePhoneLite) {
		t.Fatal("expected category 1 SKU to be eligible for seckill even when its SKU ID is not in the legacy dashboard list")
	}

	laptop := models.Sku{ID: 4, Spu: &models.Spu{CategoryID: 2}}
	if isSeckillProductSku(laptop) {
		t.Fatal("expected non-seckill category SKU to be rejected")
	}

	if isSeckillProductSku(models.Sku{ID: 22}) {
		t.Fatal("expected SKU without loaded SPU to be rejected")
	}
}
