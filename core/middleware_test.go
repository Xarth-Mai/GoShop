package core

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNoStoreAPIMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(NoStoreAPIMiddleware())
	r.GET("/api/products/1", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })

	apiResp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/products/1", nil)
	r.ServeHTTP(apiResp, req)

	if got := apiResp.Header().Get("Cache-Control"); got != "no-cache, no-store, must-revalidate" {
		t.Fatalf("Cache-Control=%q", got)
	}
	if got := apiResp.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("Pragma=%q", got)
	}
	if got := apiResp.Header().Get("Expires"); got != "0" {
		t.Fatalf("Expires=%q", got)
	}

	healthResp := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(healthResp, req)

	if got := healthResp.Header().Get("Cache-Control"); got != "" {
		t.Fatalf("health Cache-Control=%q", got)
	}
}
