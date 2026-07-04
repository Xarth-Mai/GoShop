package core

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
)

var (
	// HttpRequestsTotal 累计请求计数
	HttpRequestsTotal int64
	// TotalDurationMs 累计耗时毫秒
	TotalDurationMs int64
	// ActiveConnections 当前连接数
	ActiveConnections int64
	// HttpStatusTotals 按 HTTP status code 计数
	HttpStatusTotals [600]int64
	// GrpcRequestsTotal 累计 gRPC 请求计数
	GrpcRequestsTotal int64
	// GrpcDurationMs 累计 gRPC 耗时毫秒
	GrpcDurationMs int64
	// GrpcStatusTotals 按 gRPC status code 计数
	GrpcStatusTotals [17]int64
)

// MetricsMiddleware Prometheus 指标统计拦截器
func MetricsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		atomic.AddInt64(&ActiveConnections, 1)
		defer atomic.AddInt64(&ActiveConnections, -1)

		start := time.Now()
		c.Next()
		duration := time.Since(start).Milliseconds()

		atomic.AddInt64(&HttpRequestsTotal, 1)
		atomic.AddInt64(&TotalDurationMs, duration)
		statusCode := c.Writer.Status()
		if statusCode >= 100 && statusCode < len(HttpStatusTotals) {
			atomic.AddInt64(&HttpStatusTotals[statusCode], 1)
		}
	}
}

func RecordGRPCMetrics(code codes.Code, duration time.Duration) {
	atomic.AddInt64(&GrpcRequestsTotal, 1)
	atomic.AddInt64(&GrpcDurationMs, duration.Milliseconds())
	if code >= codes.OK && int(code) < len(GrpcStatusTotals) {
		atomic.AddInt64(&GrpcStatusTotals[code], 1)
	}
}

// ExportMetrics 导出 Prometheus 规范格式的监控指标
func ExportMetrics(c *gin.Context) {
	ctx := context.Background()

	// 1. 获取延迟队列堆积数量
	var queueLength int64 = 0
	if RedisClient != nil {
		l1, _ := RedisClient.ZCard(ctx, "seckill:delay_queue").Result()
		l2, _ := RedisClient.ZCard(ctx, "seckill:delay_queue:processing").Result()
		l3, _ := RedisClient.ZCard(ctx, "delay:order_payment_timeout").Result()
		l4, _ := RedisClient.ZCard(ctx, "delay:order_payment_timeout:processing").Result()
		queueLength = l1 + l2 + l3 + l4
	}

	// 2. 计算平均耗时 (秒)
	avgDurationSec := 0.0
	reqs := atomic.LoadInt64(&HttpRequestsTotal)
	if reqs > 0 {
		avgDurationSec = float64(atomic.LoadInt64(&TotalDurationMs)) / float64(reqs) / 1000.0
	}
	grpcReqs := atomic.LoadInt64(&GrpcRequestsTotal)
	grpcAvgDurationSec := 0.0
	if grpcReqs > 0 {
		grpcAvgDurationSec = float64(atomic.LoadInt64(&GrpcDurationMs)) / float64(grpcReqs) / 1000.0
	}

	// 3. 构建符合 Prometheus 格式的报文
	res := ""
	res += "# HELP goshop_http_requests_total Total number of HTTP requests handled.\n"
	res += "# TYPE goshop_http_requests_total counter\n"
	res += fmt.Sprintf("goshop_http_requests_total %d\n\n", reqs)

	res += "# HELP goshop_http_request_duration_seconds Average HTTP request duration in seconds.\n"
	res += "# TYPE goshop_http_request_duration_seconds gauge\n"
	res += fmt.Sprintf("goshop_http_request_duration_seconds %.6f\n\n", avgDurationSec)

	res += "# HELP goshop_http_requests_by_status_total Total number of HTTP requests by status.\n"
	res += "# TYPE goshop_http_requests_by_status_total counter\n"
	for statusCode := range HttpStatusTotals {
		count := atomic.LoadInt64(&HttpStatusTotals[statusCode])
		if count == 0 {
			continue
		}
		res += fmt.Sprintf("goshop_http_requests_by_status_total{status=\"%d\"} %d\n", statusCode, count)
	}
	res += "\n"

	res += "# HELP goshop_grpc_requests_total Total number of gRPC requests handled.\n"
	res += "# TYPE goshop_grpc_requests_total counter\n"
	res += fmt.Sprintf("goshop_grpc_requests_total %d\n\n", grpcReqs)

	res += "# HELP goshop_grpc_request_duration_seconds Average gRPC request duration in seconds.\n"
	res += "# TYPE goshop_grpc_request_duration_seconds gauge\n"
	res += fmt.Sprintf("goshop_grpc_request_duration_seconds %.6f\n\n", grpcAvgDurationSec)

	res += "# HELP goshop_grpc_requests_by_status_total Total number of gRPC requests by status.\n"
	res += "# TYPE goshop_grpc_requests_by_status_total counter\n"
	for code := range GrpcStatusTotals {
		count := atomic.LoadInt64(&GrpcStatusTotals[code])
		if count == 0 {
			continue
		}
		res += fmt.Sprintf("goshop_grpc_requests_by_status_total{status=%q} %d\n", codes.Code(code).String(), count)
	}
	res += "\n"

	res += "# HELP goshop_delay_queue_length Number of active items in the delay queue.\n"
	res += "# TYPE goshop_delay_queue_length gauge\n"
	res += fmt.Sprintf("goshop_delay_queue_length %d\n\n", queueLength)

	res += "# HELP goshop_current_connections Number of active connections currently handled.\n"
	res += "# TYPE goshop_current_connections gauge\n"
	res += fmt.Sprintf("goshop_current_connections %d\n", atomic.LoadInt64(&ActiveConnections))

	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	c.String(http.StatusOK, res)
}
