package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"GoShop/config"
	"GoShop/core"
	"GoShop/internal/testutil"

	"github.com/gin-gonic/gin"
)

func TestEnvInt(t *testing.T) {
	os.Setenv("TEST_ENV_INT", "123")
	defer os.Unsetenv("TEST_ENV_INT")
	if val := EnvInt("TEST_ENV_INT", 456); val != 123 {
		t.Errorf("expected 123, got %d", val)
	}

	if val := EnvInt("TEST_ENV_NONEXIST", 456); val != 456 {
		t.Errorf("expected 456, got %d", val)
	}

	os.Setenv("TEST_ENV_INT_INVALID", "abc")
	defer os.Unsetenv("TEST_ENV_INT_INVALID")
	if val := EnvInt("TEST_ENV_INT_INVALID", 456); val != 456 {
		t.Errorf("expected 456, got %d", val)
	}
}

func TestGetenv(t *testing.T) {
	os.Setenv("TEST_GETENV", "val")
	defer os.Unsetenv("TEST_GETENV")
	if val := getenv("TEST_GETENV", "fallback"); val != "val" {
		t.Errorf("expected val, got %s", val)
	}

	if val := getenv("TEST_GETENV_NONEXIST", "fallback"); val != "fallback" {
		t.Errorf("expected fallback, got %s", val)
	}
}

func TestServiceAddr(t *testing.T) {
	// Test defaultPort <= 0 path
	// (Note that config.GlobalConfig might not be fully initialized in pure unit test,
	// but it defaults to config.Server.Port. Let's make sure it doesn't crash)

	// Test with PORT env
	os.Setenv("PORT", "9999")
	if addr := serviceAddr(8080); addr != ":9999" {
		t.Errorf("expected :9999, got %s", addr)
	}
	os.Unsetenv("PORT")

	// Test with GOSHOP_SERVICE_PORT env
	os.Setenv("GOSHOP_SERVICE_PORT", "8888")
	if addr := serviceAddr(8080); addr != ":8888" {
		t.Errorf("expected :8888, got %s", addr)
	}
	os.Unsetenv("GOSHOP_SERVICE_PORT")

	// Test with defaultPort
	if addr := serviceAddr(7777); addr != ":7777" {
		t.Errorf("expected :7777, got %s", addr)
	}
}

func TestServiceGRPCAddr(t *testing.T) {
	oldCfg := config.GlobalConfig
	defer func() {
		config.GlobalConfig = oldCfg
		os.Unsetenv("GOSHOP_GRPC_PORT")
	}()

	os.Setenv("GOSHOP_GRPC_PORT", "9998")
	if addr, ok := serviceGRPCAddr(9101); !ok || addr != ":9998" {
		t.Fatalf("expected env grpc addr :9998 true, got %q %v", addr, ok)
	}

	os.Setenv("GOSHOP_GRPC_PORT", "0")
	if addr, ok := serviceGRPCAddr(9101); ok || addr != "" {
		t.Fatalf("expected disabled grpc addr, got %q %v", addr, ok)
	}
	os.Unsetenv("GOSHOP_GRPC_PORT")

	if addr, ok := serviceGRPCAddr(9101); !ok || addr != ":9101" {
		t.Fatalf("expected default grpc addr :9101 true, got %q %v", addr, ok)
	}

	config.GlobalConfig = &config.Config{Server: config.Server{GRPCPort: 9123}}
	if addr, ok := serviceGRPCAddr(0); !ok || addr != ":9123" {
		t.Fatalf("expected config grpc addr :9123 true, got %q %v", addr, ok)
	}

	config.GlobalConfig = &config.Config{}
	if addr, ok := serviceGRPCAddr(0); ok || addr != "" {
		t.Fatalf("expected unconfigured grpc disabled, got %q %v", addr, ok)
	}
}

func TestGRPCPortDoesNotChangeHTTPAddr(t *testing.T) {
	os.Setenv("GOSHOP_GRPC_PORT", "9101")
	defer os.Unsetenv("GOSHOP_GRPC_PORT")

	if addr := serviceAddr(8101); addr != ":8101" {
		t.Fatalf("grpc env should not affect http addr, got %s", addr)
	}
}

func TestStartsLocalOutboxPublisherOnlyForOwners(t *testing.T) {
	cases := map[string]bool{
		"":                         false,
		"goshop-order-service":     true,
		"goshop-payment-service":   true,
		"goshop-aftersale-service": true,
		"goshop-scheduler-service": false,
		"goshop-user-service":      false,
		"goshop-inventory-service": false,
		"goshop-product-service":   false,
	}
	for service, want := range cases {
		if got := startsLocalOutboxPublisher(service); got != want {
			t.Fatalf("%s startsLocalOutboxPublisher=%v, want %v", service, got, want)
		}
	}
}

func TestHealthResponseShapeCompatible(t *testing.T) {
	oldDB, oldRedis, oldNATS := core.DB, core.RedisClient, core.NATSConn
	defer func() {
		core.DB = oldDB
		core.RedisClient = oldRedis
		core.NATSConn = oldNATS
	}()
	core.DB = nil
	core.RedisClient = nil
	core.NATSConn = nil

	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerHealth(r, "test-service")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	components, ok := body["components"].(map[string]interface{})
	if !ok {
		t.Fatalf("missing components: %+v", body)
	}
	if _, ok := components["database"]; !ok {
		t.Fatalf("missing database component: %+v", components)
	}
	if _, ok := components["redis"]; !ok {
		t.Fatalf("missing redis component: %+v", components)
	}
	if _, ok := components["nats"]; ok {
		t.Fatalf("health response should not add nats component: %+v", components)
	}
}

func TestReadyReportsUnavailableDependencies(t *testing.T) {
	oldDB, oldRedis, oldNATS := core.DB, core.RedisClient, core.NATSConn
	defer func() {
		core.DB = oldDB
		core.RedisClient = oldRedis
		core.NATSConn = oldNATS
	}()

	core.DB = testutil.SetupTestDB(t)
	core.RedisClient = nil
	core.NATSConn = nil

	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerHealth(r, "test-service")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["status"] != "NOT_READY" {
		t.Fatalf("expected NOT_READY, got %+v", body)
	}
	components := body["components"].(map[string]interface{})
	if components["database"] != "OK" || components["redis"] != "DISCONNECTED" || components["nats"] != "DISCONNECTED" {
		t.Fatalf("unexpected readiness components: %+v", components)
	}
}
