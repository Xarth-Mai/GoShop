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

func TestSeckillProductSkuUsesSpuFlag(t *testing.T) {
	claudePhoneLite := models.Sku{ID: 22, Spu: &models.Spu{CategoryID: 2, IsSeckill: true}}
	if !isSeckillProductSku(claudePhoneLite) {
		t.Fatal("expected configured seckill SKU to be eligible regardless of category")
	}

	laptop := models.Sku{ID: 4, Spu: &models.Spu{CategoryID: 1, IsSeckill: false}}
	if isSeckillProductSku(laptop) {
		t.Fatal("expected unconfigured SKU to be rejected even in smart phone category")
	}

	if isSeckillProductSku(models.Sku{ID: 22}) {
		t.Fatal("expected SKU without loaded SPU to be rejected")
	}
}
