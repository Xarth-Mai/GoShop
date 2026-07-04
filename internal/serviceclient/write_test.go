package serviceclient_test

import (
	"net"
	"testing"

	"GoShop/core"
	"GoShop/internal/grpcserver"
	"GoShop/internal/serviceclient"
	"GoShop/internal/testutil"
	"GoShop/models"

	"google.golang.org/grpc"
	"gorm.io/gorm"
)

func TestReserveReleaseStockGRPC(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "0")

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.UnaryInterceptor(core.InternalUnaryServerInterceptor()))
	if !grpcserver.RegisterGeneratedService(srv, "goshop-inventory-service") {
		t.Fatal("inventory gRPC service not registered")
	}
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()
	t.Setenv("GOSHOP_INVENTORY_GRPC_ADDR", lis.Addr().String())

	const orderID = "GRPC-RESERVE-RELEASE-01"
	if err := serviceclient.ReserveStock(db, orderID, 1, []serviceclient.ReserveStockItem{{SkuID: 1, Qty: 2}}); err != nil {
		t.Fatalf("grpc reserve failed: %v", err)
	}
	assertInventory(t, db, 85, 2)

	if err := serviceclient.ReleaseStock(db, orderID); err != nil {
		t.Fatalf("grpc release failed: %v", err)
	}
	assertInventory(t, db, 87, 0)
}

func TestReserveReleaseStockFallback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	core.DB = db
	core.ReplicaDB = db
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "1")
	t.Setenv("GOSHOP_INVENTORY_GRPC_ADDR", "127.0.0.1:1")

	const orderID = "HTTP-FALLBACK-RESERVE-RELEASE-01"
	if err := serviceclient.ReserveStock(db, orderID, 1, []serviceclient.ReserveStockItem{{SkuID: 1, Qty: 2}}); err != nil {
		t.Fatalf("fallback reserve failed: %v", err)
	}
	assertInventory(t, db, 85, 2)

	if err := serviceclient.ReleaseStock(db, orderID); err != nil {
		t.Fatalf("fallback release failed: %v", err)
	}
	assertInventory(t, db, 87, 0)
}

func assertInventory(t *testing.T, db *gorm.DB, available, reserved int) {
	t.Helper()
	var inv models.SkuInventory
	if err := db.First(&inv, "sku_id = ?", 1).Error; err != nil {
		t.Fatal(err)
	}
	if inv.Available != available || inv.Reserved != reserved {
		t.Fatalf("expected available=%d reserved=%d, got available=%d reserved=%d", available, reserved, inv.Available, inv.Reserved)
	}
}
