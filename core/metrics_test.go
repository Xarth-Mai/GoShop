package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMetricsMiddlewareRecordsHTTPStatus(t *testing.T) {
	resetHTTPMetrics()
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(MetricsMiddleware())
	r.GET("/ok", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/missing", func(c *gin.Context) { c.Status(http.StatusNotFound) })
	r.GET("/metrics", ExportMetrics)

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/missing", nil))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	body := w.Body.String()
	for _, want := range []string{
		"goshop_http_requests_total 2",
		`goshop_http_requests_by_status_total{status="200"} 1`,
		`goshop_http_requests_by_status_total{status="404"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q in:\n%s", want, body)
		}
	}
}

func resetHTTPMetrics() {
	atomic.StoreInt64(&HttpRequestsTotal, 0)
	atomic.StoreInt64(&TotalDurationMs, 0)
	atomic.StoreInt64(&ActiveConnections, 0)
	for i := range HttpStatusTotals {
		atomic.StoreInt64(&HttpStatusTotals[i], 0)
	}
}
