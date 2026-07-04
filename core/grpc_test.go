package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestInternalUnaryServerInterceptorToken(t *testing.T) {
	oldToken, oldLogger := InternalToken, Logger
	InternalToken, Logger = "secret", zap.NewNop()
	defer func() {
		InternalToken, Logger = oldToken, oldLogger
	}()

	interceptor := InternalUnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/goshop.product.v1.ProductInternalService/GetSku"}
	called := false
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		called = true
		return "ok", nil
	}

	if _, err := interceptor(context.Background(), nil, info, handler); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("missing token code=%v, err=%v", status.Code(err), err)
	}
	if called {
		t.Fatal("handler should not run without token")
	}

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		GRPCInternalTokenMetadata, "secret",
		GRPCRequestIDMetadata, "rid-1",
	))
	resp, err := interceptor(ctx, nil, info, handler)
	if err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if resp != "ok" || !called {
		t.Fatalf("handler result=%v called=%v", resp, called)
	}
}

func TestInternalUnaryServerInterceptorRecordsMetrics(t *testing.T) {
	oldToken, oldLogger := InternalToken, Logger
	InternalToken, Logger = "secret", zap.NewNop()
	defer func() {
		InternalToken, Logger = oldToken, oldLogger
	}()

	resetGRPCMetrics()

	interceptor := InternalUnaryServerInterceptor()
	info := &grpc.UnaryServerInfo{FullMethod: "/goshop.product.v1.ProductInternalService/GetSku"}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return "ok", nil
	}

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(GRPCInternalTokenMetadata, "secret"))
	if _, err := interceptor(ctx, nil, info, handler); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if _, err := interceptor(context.Background(), nil, info, handler); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("missing token code=%v, err=%v", status.Code(err), err)
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	ExportMetrics(c)

	body := w.Body.String()
	for _, want := range []string{
		"goshop_grpc_requests_total 2",
		`goshop_grpc_requests_by_status_total{status="OK"} 1`,
		`goshop_grpc_requests_by_status_total{status="Unauthenticated"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q in:\n%s", want, body)
		}
	}
}

func resetGRPCMetrics() {
	atomic.StoreInt64(&GrpcRequestsTotal, 0)
	atomic.StoreInt64(&GrpcDurationMs, 0)
	for i := range GrpcStatusTotals {
		atomic.StoreInt64(&GrpcStatusTotals[i], 0)
	}
}
