package core

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"gorm.io/gorm"
)

type grpcConnKey struct {
	service string
	addr    string
}

var grpcConnCache sync.Map
var grpcClientTimeout = 2 * time.Second

// GetGRPCConn returns a cached gRPC connection for the given service.
// It also returns a context with timeout and internal token metadata.
func GetGRPCConn(service string, db *gorm.DB) (context.Context, context.CancelFunc, *grpc.ClientConn, error) {
	addr, err := grpcAddr(service)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), grpcClientTimeout)
	ctx = metadata.AppendToOutgoingContext(ctx,
		GRPCInternalTokenMetadata, InternalToken,
		GRPCRequestIDMetadata, requestIDForGRPC(service, db),
	)

	conn, err := cachedGRPCConn(service, addr)
	if err != nil {
		cancel()
		return nil, nil, nil, err
	}
	return ctx, cancel, conn, nil
}

func cachedGRPCConn(service, addr string) (*grpc.ClientConn, error) {
	key := grpcConnKey{service: service, addr: addr}
	if conn, ok := grpcConnCache.Load(key); ok {
		cached := conn.(*grpc.ClientConn)
		switch cached.GetState() {
		case connectivity.Ready, connectivity.Idle, connectivity.Connecting:
			return cached, nil
		default:
			grpcConnCache.Delete(key)
			_ = cached.Close()
		}
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	actual, loaded := grpcConnCache.LoadOrStore(key, conn)
	if loaded {
		_ = conn.Close()
		return actual.(*grpc.ClientConn), nil
	}
	return conn, nil
}

func grpcAddr(service string) (string, error) {
	key := "GOSHOP_" + strings.ToUpper(strings.ReplaceAll(service, "-", "_")) + "_GRPC_ADDR"
	if addr := os.Getenv(key); addr != "" {
		return addr, nil
	}
	ports := map[string]int{
		"user":      9101,
		"product":   9102,
		"inventory": 9103,
		"promotion": 9104,
		"order":     9105,
		"payment":   9106,
		"aftersale": 9107,
		"cart":      9108,
	}
	port, ok := ports[service]
	if !ok {
		return "", fmt.Errorf("unknown gRPC service %q", service)
	}
	return "127.0.0.1:" + strconv.Itoa(port), nil
}

func requestIDForGRPC(service string, db *gorm.DB) string {
	if db != nil && db.Statement != nil {
		if requestID := RequestIDFromContext(db.Statement.Context); requestID != "" {
			return requestID
		}
	}
	if current := CurrentRequestID(); current != "" {
		return current
	}
	return "grpc-" + service + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
}
