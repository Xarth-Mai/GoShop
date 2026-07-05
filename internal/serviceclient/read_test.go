package serviceclient_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"GoShop/core"
	"GoShop/internal/grpcserver"
	"GoShop/internal/serviceclient"
	"GoShop/internal/testutil"
	"GoShop/models"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func startGeneratedService(t *testing.T, serviceName, envKey string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.UnaryInterceptor(core.InternalUnaryServerInterceptor()))
	if !grpcserver.RegisterGeneratedService(srv, serviceName) {
		t.Fatalf("%s gRPC service not registered", serviceName)
	}
	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(srv.Stop)
	t.Setenv(envKey, lis.Addr().String())
}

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

func TestGetSkuInventoryGRPCAndFallback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db

	t.Run("grpc", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		startGeneratedService(t, "goshop-inventory-service", "GOSHOP_INVENTORY_GRPC_ADDR")

		stock, err := serviceclient.GetSkuInventory(db, 1)
		if err != nil {
			t.Fatalf("grpc sku inventory failed: %v", err)
		}
		if stock.Available <= 0 {
			t.Fatalf("available=%d, want > 0", stock.Available)
		}
	})

	t.Run("fallback", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		t.Setenv("GOSHOP_INVENTORY_GRPC_ADDR", "127.0.0.1:1")
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/internal/inventory/skus/1" {
				t.Fatalf("unexpected path: %s", r.URL.String())
			}
			_ = json.NewEncoder(w).Encode(map[string]int{"available": 33})
		}))
		defer server.Close()
		t.Setenv("GOSHOP_INVENTORY_HTTP_ADDR", server.Listener.Addr().String())
		stock, err := serviceclient.GetSkuInventory(db, 1)
		if err != nil {
			t.Fatalf("fallback sku inventory failed: %v", err)
		}
		if stock.Available != 33 {
			t.Fatalf("available=%d, want 33", stock.Available)
		}
	})

	t.Run("not found does not fallback", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		startGeneratedService(t, "goshop-inventory-service", "GOSHOP_INVENTORY_GRPC_ADDR")
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatalf("HTTP fallback should not be called for gRPC NotFound")
		}))
		defer server.Close()
		t.Setenv("GOSHOP_INVENTORY_HTTP_ADDR", server.Listener.Addr().String())

		if _, err := serviceclient.GetSkuInventory(db, 999999); err == nil {
			t.Fatal("expected gRPC NotFound error")
		}
	})
}

func TestGetReviewEligibilityGRPCAndFallback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	order := models.Order{
		ID:          "ORDER-REVIEW-ELIGIBLE",
		UserID:      1,
		Status:      models.OrderStatusCompleted,
		TotalAmount: 100,
		Items:       []models.OrderItem{{SkuID: 1, Quantity: 1, Price: 100, PayableAmount: 100}},
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}

	t.Run("grpc", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		startGeneratedService(t, "goshop-order-service", "GOSHOP_ORDER_GRPC_ADDR")

		eligible, err := serviceclient.GetReviewEligibility(db, order.ID, 1, 1)
		if err != nil {
			t.Fatalf("grpc review eligibility failed: %v", err)
		}
		if !eligible {
			t.Fatal("expected eligible")
		}
	})

	t.Run("fallback", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		t.Setenv("GOSHOP_ORDER_GRPC_ADDR", "127.0.0.1:1")
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/internal/orders/"+order.ID+"/review-eligibility" {
				t.Fatalf("unexpected path: %s", r.URL.String())
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"eligible": true})
		}))
		defer server.Close()
		t.Setenv("GOSHOP_ORDER_HTTP_ADDR", server.Listener.Addr().String())
		eligible, err := serviceclient.GetReviewEligibility(db, order.ID, 1, 1)
		if err != nil {
			t.Fatalf("fallback review eligibility failed: %v", err)
		}
		if !eligible {
			t.Fatal("expected eligible")
		}
	})
}

func TestListReviewsByOrderGRPCAndFallback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	reviews := []models.ProductReview{
		{UserID: 1, Username: "u1", SpuID: 1, SkuID: 1, OrderID: "ORDER-WITH-REVIEWS", Rating: 5, Comment: "ok", Images: "[]", Status: 1},
		{UserID: 2, Username: "u2", SpuID: 1, SkuID: 1, OrderID: "ORDER-WITH-REVIEWS", Rating: 4, Comment: "other", Images: "[]", Status: 1},
	}
	if err := db.Create(&reviews).Error; err != nil {
		t.Fatalf("create reviews: %v", err)
	}

	t.Run("grpc filters user", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		startGeneratedService(t, "goshop-product-service", "GOSHOP_PRODUCT_GRPC_ADDR")

		got, err := serviceclient.ListReviewsByOrder(db, "ORDER-WITH-REVIEWS", 1)
		if err != nil {
			t.Fatalf("grpc list reviews failed: %v", err)
		}
		if len(got) != 1 || got[0].UserID != 1 || got[0].Comment != "ok" {
			t.Fatalf("unexpected reviews: %+v", got)
		}
	})

	t.Run("fallback filters user", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		t.Setenv("GOSHOP_PRODUCT_GRPC_ADDR", "127.0.0.1:1")
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/internal/reviews/by-order/ORDER-WITH-REVIEWS" {
				t.Fatalf("unexpected path: %s", r.URL.String())
			}
			_ = json.NewEncoder(w).Encode([]models.ProductReview{reviews[0]})
		}))
		defer server.Close()
		t.Setenv("GOSHOP_PRODUCT_HTTP_ADDR", server.Listener.Addr().String())
		got, err := serviceclient.ListReviewsByOrder(db, "ORDER-WITH-REVIEWS", 1)
		if err != nil {
			t.Fatalf("fallback list reviews failed: %v", err)
		}
		if len(got) != 1 || got[0].UserID != 1 {
			t.Fatalf("unexpected reviews: %+v", got)
		}
	})
}

func TestAfterSaleReportingGRPCAndFallback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	afterSale := models.AfterSaleOrder{
		ID:          "AS-READ-1",
		OrderID:     "ORDER-AS-READ",
		UserID:      1,
		Type:        1,
		Status:      models.AfterSaleStatusApplying,
		Reason:      "test",
		ApplyAmount: 100,
	}
	refund := models.RefundOrder{
		ID:             "REF-READ-1",
		PaymentOrderID: "PAY-READ-1",
		OrderID:        afterSale.OrderID,
		AfterSaleID:    afterSale.ID,
		Amount:         100,
		Status:         models.RefundStatusSuccess,
		IdempotencyKey: "refund-read-1",
	}
	if err := db.Create(&afterSale).Error; err != nil {
		t.Fatalf("create aftersale: %v", err)
	}
	if err := db.Create(&refund).Error; err != nil {
		t.Fatalf("create refund: %v", err)
	}

	t.Run("grpc", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		startGeneratedService(t, "goshop-aftersale-service", "GOSHOP_AFTERSALE_GRPC_ADDR")

		count, err := serviceclient.GetPendingAfterSaleCount(db)
		if err != nil {
			t.Fatalf("grpc pending count failed: %v", err)
		}
		if count < 1 {
			t.Fatalf("count=%d, want >= 1", count)
		}
		refunds, err := serviceclient.ListAllRefunds(db)
		if err != nil {
			t.Fatalf("grpc all refunds failed: %v", err)
		}
		if !hasRefund(refunds, refund.ID) {
			t.Fatalf("missing refund %s in %+v", refund.ID, refunds)
		}
	})

	t.Run("fallback", func(t *testing.T) {
		t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")
		t.Setenv("GOSHOP_AFTERSALE_GRPC_ADDR", "127.0.0.1:1")
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/internal/aftersales/pending-count":
				_ = json.NewEncoder(w).Encode(map[string]int64{"count": 1})
			case "/api/internal/aftersales/all-refunds":
				_ = json.NewEncoder(w).Encode([]models.RefundOrder{refund})
			default:
				t.Fatalf("unexpected path: %s", r.URL.String())
			}
		}))
		defer server.Close()
		t.Setenv("GOSHOP_AFTERSALE_HTTP_ADDR", server.Listener.Addr().String())
		count, err := serviceclient.GetPendingAfterSaleCount(db)
		if err != nil {
			t.Fatalf("fallback pending count failed: %v", err)
		}
		if count < 1 {
			t.Fatalf("count=%d, want >= 1", count)
		}
		refunds, err := serviceclient.ListAllRefunds(db)
		if err != nil {
			t.Fatalf("fallback all refunds failed: %v", err)
		}
		if !hasRefund(refunds, refund.ID) {
			t.Fatalf("missing refund %s in %+v", refund.ID, refunds)
		}
	})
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

func hasRefund(refunds []models.RefundOrder, id string) bool {
	for _, refund := range refunds {
		if refund.ID == id {
			return true
		}
	}
	return false
}
