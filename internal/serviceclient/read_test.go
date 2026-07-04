package serviceclient_test

import (
	"context"
	"net"
	"testing"
	"time"

	"GoShop/core"
	"GoShop/internal/grpcserver"
	"GoShop/internal/serviceclient"
	"GoShop/internal/testutil"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestGetProductCartSummaryGRPC(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	seenRequestID := make(chan string, 1)
	captureRequestID := func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if values := md.Get(core.GRPCRequestIDMetadata); len(values) > 0 {
				select {
				case seenRequestID <- values[0]:
				default:
				}
			}
		}
		return handler(ctx, req)
	}
	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(captureRequestID, core.InternalUnaryServerInterceptor()))
	if !grpcserver.RegisterGeneratedService(srv, "goshop-product-service") {
		t.Fatal("product gRPC service not registered")
	}
	go func() {
		_ = srv.Serve(lis)
	}()
	defer srv.Stop()
	t.Setenv("GOSHOP_PRODUCT_GRPC_ADDR", lis.Addr().String())

	clientDB := db.WithContext(core.ContextWithRequestID(context.Background(), "rid-grpc"))
	summary, err := serviceclient.GetProductCartSummary(clientDB, 1)
	if err != nil {
		t.Fatalf("grpc cart summary failed: %v", err)
	}
	select {
	case got := <-seenRequestID:
		if got != "rid-grpc" {
			t.Fatalf("grpc request id=%q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("missing grpc request id")
	}
	if summary.SkuID != 1 || summary.SpuID == 0 || summary.SpuName == "" || summary.Price == 0 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestGetProductCartSummaryFallback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "1")
	t.Setenv("GOSHOP_PRODUCT_GRPC_ADDR", "127.0.0.1:1")

	summary, err := serviceclient.GetProductCartSummary(db, 1)
	if err != nil {
		t.Fatalf("fallback cart summary failed: %v", err)
	}
	if summary.SkuID != 1 || summary.SpuName == "" {
		t.Fatalf("unexpected fallback summary: %+v", summary)
	}
}

func TestListCouponCandidatesGRPC(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.UnaryInterceptor(core.InternalUnaryServerInterceptor()))
	if !grpcserver.RegisterGeneratedService(srv, "goshop-promotion-service") {
		t.Fatal("promotion gRPC service not registered")
	}
	go func() {
		_ = srv.Serve(lis)
	}()
	defer srv.Stop()
	t.Setenv("GOSHOP_PROMOTION_GRPC_ADDR", lis.Addr().String())

	candidates, err := serviceclient.ListCouponCandidates(db, 1, 2, 39900)
	if err != nil {
		t.Fatalf("grpc coupon candidates failed: %v", err)
	}
	coupon1, ok := findCouponCandidate(candidates, 1)
	if !ok || !coupon1.Available || coupon1.DiscountAmount != 1000 {
		t.Fatalf("unexpected coupon 1: %+v ok=%v", coupon1, ok)
	}
	coupon2, ok := findCouponCandidate(candidates, 2)
	if !ok || coupon2.Available || coupon2.Reason == "" {
		t.Fatalf("unexpected coupon 2: %+v ok=%v", coupon2, ok)
	}
}

func TestListCouponCandidatesFallback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
	t.Setenv("GOSHOP_PROMOTION_GRPC_ADDR", "127.0.0.1:1")

	candidates, err := serviceclient.ListCouponCandidates(db, 1, 0, 39900)
	if err != nil {
		t.Fatalf("fallback coupon candidates failed: %v", err)
	}
	coupon1, ok := findCouponCandidate(candidates, 1)
	if !ok || !coupon1.Available || coupon1.DiscountAmount != 1000 {
		t.Fatalf("unexpected fallback coupon 1: %+v ok=%v", coupon1, ok)
	}
}

func findCouponCandidate(candidates []serviceclient.CouponCandidate, userCouponID uint) (serviceclient.CouponCandidate, bool) {
	for _, candidate := range candidates {
		if candidate.UserCouponID == userCouponID {
			return candidate, true
		}
	}
	return serviceclient.CouponCandidate{}, false
}
