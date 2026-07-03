package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"GoShop/core"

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
	if got := seckillStockKey(3); got != "seckill:stock:3" {
		t.Fatalf("expected sku 3 stock key, got %q", got)
	}
	if !isSeckillSku(3) || isSeckillSku(4) {
		t.Fatal("expected only configured seckill SKUs to be allowed")
	}
}
