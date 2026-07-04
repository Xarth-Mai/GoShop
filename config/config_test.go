package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitConfigAppliesK8sEnvOverrides(t *testing.T) {
	t.Setenv("GOSHOP_INTERNAL_TOKEN", "internal-secret")
	t.Setenv("GOSHOP_JWT_SECRET", "jwt-secret")
	t.Setenv("GOSHOP_REDIS_ADDR", "valkey.example:6379")
	t.Setenv("GOSHOP_REDIS_PASSWORD", "redis-secret")
	t.Setenv("GOSHOP_REDIS_DB", "2")
	t.Setenv("GOSHOP_NATS_URL", "nats://nats.example:4222")
	t.Setenv("GOSHOP_POSTGRES_HOST", "postgres.example")
	t.Setenv("GOSHOP_POSTGRES_USER", "goshop")
	t.Setenv("GOSHOP_DB_PASSWORD", "db-secret")

	configPath := writeTempConfig(t)
	if err := InitConfig(configPath); err != nil {
		t.Fatalf("InitConfig() error = %v", err)
	}

	if GlobalConfig.Server.InternalToken != "internal-secret" {
		t.Fatalf("internal token override missing")
	}
	if GlobalConfig.JWT.Secret != "jwt-secret" {
		t.Fatalf("jwt secret override missing")
	}
	if GlobalConfig.Redis.Addr != "valkey.example:6379" || GlobalConfig.Redis.Password != "redis-secret" || GlobalConfig.Redis.DB != 2 {
		t.Fatalf("redis overrides missing: %+v", GlobalConfig.Redis)
	}
	if GlobalConfig.NATS.URL != "nats://nats.example:4222" {
		t.Fatalf("nats override missing: %s", GlobalConfig.NATS.URL)
	}

	dsn := GlobalConfig.Database.Services["goshop-order-service"]
	for _, want := range []string{"host=postgres.example", "user=goshop", "password=db-secret", "dbname=goshop_order"} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("order dsn %q does not contain %q", dsn, want)
		}
	}
}

func TestInitConfigAllowsServiceDSNOverride(t *testing.T) {
	t.Setenv("GOSHOP_ORDER_DB_DSN", "host=one-off dbname=orders")

	configPath := writeTempConfig(t)
	if err := InitConfig(configPath); err != nil {
		t.Fatalf("InitConfig() error = %v", err)
	}

	if got := GlobalConfig.Database.Services["goshop-order-service"]; got != "host=one-off dbname=orders" {
		t.Fatalf("order dsn = %q", got)
	}
}

func writeTempConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	data, err := os.ReadFile("../config.example.yaml")
	if err != nil {
		t.Fatalf("read config.example.yaml: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}
