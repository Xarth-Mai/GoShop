package core

import (
	"context"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	GRPCInternalTokenMetadata = "x-internal-token"
	GRPCRequestIDMetadata     = "x-request-id"
)

// InternalToken 内部 gRPC 鉴权 Token。
var InternalToken = "goshop_internal_communication_secret_token"

func InternalUnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		start := time.Now()
		requestID := grpcRequestID(ctx)

		if !isGRPCHealthMethod(info.FullMethod) && !validGRPCInternalToken(ctx) {
			err := status.Error(codes.Unauthenticated, "invalid internal token")
			duration := time.Since(start)
			code := status.Code(err)
			RecordGRPCMetrics(code, duration)
			logGRPCRequest(info.FullMethod, requestID, duration, code)
			return nil, err
		}

		resp, err := handler(ctx, req)
		duration := time.Since(start)
		code := status.Code(err)
		RecordGRPCMetrics(code, duration)
		logGRPCRequest(info.FullMethod, requestID, duration, code)
		return resp, err
	}
}

func validGRPCInternalToken(ctx context.Context) bool {
	if InternalToken == "" {
		return false
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return false
	}
	for _, token := range md.Get(GRPCInternalTokenMetadata) {
		if token == InternalToken {
			return true
		}
	}
	return false
}

func grpcRequestID(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	if values := md.Get(GRPCRequestIDMetadata); len(values) > 0 {
		return values[0]
	}
	if values := md.Get("request-id"); len(values) > 0 {
		return values[0]
	}
	return ""
}

func isGRPCHealthMethod(method string) bool {
	return method == "/grpc.health.v1.Health/Check" || method == "/grpc.health.v1.Health/Watch"
}

func logGRPCRequest(method, requestID string, duration time.Duration, code codes.Code) {
	if Logger == nil {
		return
	}
	Logger.Info("gRPC request",
		zap.String("method", method),
		zap.Duration("duration", duration),
		zap.String("status", code.String()),
		zap.String("request_id", requestID),
	)
}
