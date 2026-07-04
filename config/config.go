package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   Server   `yaml:"server"`
	Database Database `yaml:"database"`
	Redis    Redis    `yaml:"redis"`
	JWT      JWT      `yaml:"jwt"`
	NATS     NATS     `yaml:"nats"`
}

type Server struct {
	Port          int    `yaml:"port"`
	GRPCPort      int    `yaml:"grpc_port"`
	Mode          string `yaml:"mode"`
	InternalToken string `yaml:"internal_token"`
}

type Database struct {
	MaxIdleConns    int               `yaml:"max_idle_conns"`
	MaxOpenConns    int               `yaml:"max_open_conns"`
	ConnMaxLifetime int               `yaml:"conn_max_lifetime"`
	Services        map[string]string `yaml:"services"` // 各服务专属库的 GORM DSN 配置
}

type Redis struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
	PoolSize int    `yaml:"pool_size"`
}

type JWT struct {
	Secret        string `yaml:"secret"`
	Expire        int    `yaml:"expire"`
	RefreshExpire int    `yaml:"refresh_expire"`
}

type NATS struct {
	URL string `yaml:"url"`
}

var GlobalConfig *Config

// InitConfig 加载并解析配置文件
func InitConfig(configPath string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var cfg Config
	err = yaml.Unmarshal(data, &cfg)
	if err != nil {
		return err
	}
	applyEnvOverrides(&cfg)
	GlobalConfig = &cfg
	return nil
}

func applyEnvOverrides(cfg *Config) {
	if value := os.Getenv("GOSHOP_INTERNAL_TOKEN"); value != "" {
		cfg.Server.InternalToken = value
	}
	if value := os.Getenv("GOSHOP_JWT_SECRET"); value != "" {
		cfg.JWT.Secret = value
	}
	if value := os.Getenv("GOSHOP_REDIS_ADDR"); value != "" {
		cfg.Redis.Addr = value
	}
	if value := os.Getenv("GOSHOP_REDIS_PASSWORD"); value != "" {
		cfg.Redis.Password = value
	}
	if value := envInt("GOSHOP_REDIS_DB"); value != nil {
		cfg.Redis.DB = *value
	}
	if value := envInt("GOSHOP_REDIS_POOL_SIZE"); value != nil {
		cfg.Redis.PoolSize = *value
	}
	if value := os.Getenv("GOSHOP_NATS_URL"); value != "" {
		cfg.NATS.URL = value
	}

	applyDatabaseEnvOverrides(cfg)
}

func applyDatabaseEnvOverrides(cfg *Config) {
	if cfg.Database.Services == nil {
		cfg.Database.Services = map[string]string{}
	}
	for service := range serviceDBNames() {
		if dsn := os.Getenv(serviceDSNEnv(service)); dsn != "" {
			cfg.Database.Services[service] = dsn
		}
	}

	host := os.Getenv("GOSHOP_POSTGRES_HOST")
	if host == "" {
		return
	}

	port := getenv("GOSHOP_POSTGRES_PORT", "5432")
	user := getenv("GOSHOP_POSTGRES_USER", "postgres")
	password := os.Getenv("GOSHOP_DB_PASSWORD")
	sslMode := getenv("GOSHOP_POSTGRES_SSLMODE", "disable")
	timezone := getenv("GOSHOP_POSTGRES_TIMEZONE", "Asia/Shanghai")
	prefix := getenv("GOSHOP_DB_NAME_PREFIX", "goshop")

	for service, suffix := range serviceDBNames() {
		cfg.Database.Services[service] = fmt.Sprintf(
			"host=%s port=%s user=%s password=%s dbname=%s_%s sslmode=%s TimeZone=%s",
			host, port, user, password, prefix, suffix, sslMode, timezone,
		)
	}
}

func serviceDSNEnv(service string) string {
	name := strings.TrimPrefix(service, "goshop-")
	name = strings.TrimSuffix(name, "-service")
	name = strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	return "GOSHOP_" + name + "_DB_DSN"
}

func serviceDBNames() map[string]string {
	return map[string]string{
		"goshop-user-service":      "user",
		"goshop-product-service":   "product",
		"goshop-inventory-service": "inventory",
		"goshop-promotion-service": "promotion",
		"goshop-order-service":     "order",
		"goshop-payment-service":   "payment",
		"goshop-aftersale-service": "aftersale",
		"goshop-cart-service":      "cart",
		"goshop-scheduler-service": "scheduler",
	}
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string) *int {
	value := os.Getenv(key)
	if value == "" {
		return nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil
	}
	return &parsed
}
