package serviceclient

import "testing"

func TestCachedGRPCConnReusesServiceAddress(t *testing.T) {
	resetGRPCConnCacheForTest()
	t.Cleanup(resetGRPCConnCacheForTest)

	first, err := cachedGRPCConn("product", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := cachedGRPCConn("product", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("expected same service/address to reuse grpc connection")
	}

	otherService, err := cachedGRPCConn("inventory", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if otherService == first {
		t.Fatal("expected different service to use a different grpc connection")
	}

	otherAddr, err := cachedGRPCConn("product", "127.0.0.1:2")
	if err != nil {
		t.Fatal(err)
	}
	if otherAddr == first {
		t.Fatal("expected different address to use a different grpc connection")
	}
}
