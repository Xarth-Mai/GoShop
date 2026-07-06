package core

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc/codes"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "goshop_http_requests_total",
		Help: "Total number of HTTP requests handled.",
	}, []string{"status"})

	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "goshop_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{})

	grpcRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "goshop_grpc_requests_total",
		Help: "Total number of gRPC requests handled.",
	}, []string{"status"})

	grpcRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "goshop_grpc_request_duration_seconds",
		Help:    "gRPC request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{})

	activeConnections = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "goshop_current_connections",
		Help: "Number of active connections currently handled.",
	})
)

func init() {
	prometheus.MustRegister(prometheus.NewGaugeFunc(
		prometheus.GaugeOpts{
			Name: "goshop_delay_queue_length",
			Help: "Number of active items in the delay queue.",
		},
		func() float64 {
			if RedisClient == nil {
				return 0
			}
			ctx := context.Background()
			l1, _ := RedisClient.ZCard(ctx, "seckill:delay_queue").Result()
			l2, _ := RedisClient.ZCard(ctx, "seckill:delay_queue:processing").Result()
			l3, _ := RedisClient.ZCard(ctx, "delay:order_payment_timeout").Result()
			l4, _ := RedisClient.ZCard(ctx, "delay:order_payment_timeout:processing").Result()
			return float64(l1 + l2 + l3 + l4)
		},
	))
}

// MetricsMiddleware Prometheus 指标统计拦截器
func MetricsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		activeConnections.Inc()
		defer activeConnections.Dec()

		start := time.Now()
		c.Next()
		duration := time.Since(start).Seconds()

		statusCode := strconv.Itoa(c.Writer.Status())
		httpRequestsTotal.WithLabelValues(statusCode).Inc()
		httpRequestDuration.WithLabelValues().Observe(duration)
	}
}

func RecordGRPCMetrics(code codes.Code, duration time.Duration) {
	statusStr := code.String()
	grpcRequestsTotal.WithLabelValues(statusStr).Inc()
	grpcRequestDuration.WithLabelValues().Observe(duration.Seconds())
}

// ExportMetrics 导出 Prometheus 规范格式的监控指标
func ExportMetrics(c *gin.Context) {
	promhttp.Handler().ServeHTTP(c.Writer, c.Request)
}
