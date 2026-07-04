package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"GoShop/config"
	"GoShop/core"
	"GoShop/internal/outbox"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ServiceOptions struct {
	Name        string
	DefaultPort int
	Background  func(ctx context.Context)
	Register    func(*gin.Engine)
}

func RunService(opts ServiceOptions) {
	core.InitLogger()
	defer core.Logger.Sync()

	configPath := getenv("GOSHOP_CONFIG", "config.yaml")
	if err := config.InitConfig(configPath); err != nil {
		core.Logger.Fatal("解析配置文件失败", zap.String("service", opts.Name), zap.Error(err))
	}

	cfg := config.GlobalConfig
	if cfg.Server.InternalToken != "" {
		core.InternalToken = cfg.Server.InternalToken
	}
	gin.SetMode(cfg.Server.Mode)

	if err := validateServiceConfig(opts, cfg); err != nil {
		core.Logger.Fatal("服务配置不完整", zap.String("service", opts.Name), zap.Error(err))
	}
	if err := core.InitDB(opts.Name); err != nil {
		core.Logger.Fatal("数据库初始化失败", zap.String("service", opts.Name), zap.Error(err))
	}

	if err := core.InitRedis(); err != nil {
		core.Logger.Fatal("Redis/Valkey 初始化失败", zap.String("service", opts.Name), zap.Error(err))
	}

	if err := core.InitNATS(); err != nil {
		core.Logger.Fatal("NATS 初始化失败", zap.String("service", opts.Name), zap.Error(err))
	} else if opts.Name == "goshop-scheduler-service" {
		// scheduler 服务自动声明全局消息持久化 Stream
		if err := core.CreateOrUpdateStream("GOSHOP_EVENTS", []string{"goshop.events.>"}); err != nil {
			core.Logger.Error("声明 NATS Stream 失败", zap.Error(err))
		}
	}

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), core.MetricsMiddleware(), core.NoStoreAPIMiddleware())
	registerHealth(r, opts.Name)
	r.GET("/metrics", core.ExportMetrics)

	rootCtx, rootCancel := context.WithCancel(context.Background())
	defer rootCancel()

	if opts.Register != nil {
		opts.Register(r)
	}
	if opts.Background != nil {
		go opts.Background(rootCtx)
	}

	if core.DB != nil && startsLocalOutboxPublisher(opts.Name) {
		go func() {
			time.Sleep(1 * time.Second)
			core.Logger.Info("Auto starting local outbox publisher", zap.String("service", opts.Name))
			outbox.NewPublisher(core.DB, core.Logger).Start(rootCtx)
		}()
	}

	addr := serviceAddr(opts.DefaultPort)
	srv := &http.Server{
		Addr:    addr,
		Handler: r,
	}

	go func() {
		core.Logger.Info("GoShop service starting", zap.String("service", opts.Name), zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			core.Logger.Fatal("服务启动失败", zap.String("service", opts.Name), zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	core.Logger.Info("Shutting down service...", zap.String("service", opts.Name))

	rootCancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		core.Logger.Fatal("Server forced to shutdown", zap.String("service", opts.Name), zap.Error(err))
	}
	core.Logger.Info("Service exited gracefully", zap.String("service", opts.Name))
}

func registerHealth(r *gin.Engine, serviceName string) {
	r.GET("/health", func(c *gin.Context) {
		status := "UP"
		statusCode := http.StatusOK

		dbStatus := "OK"
		if core.DB == nil {
			dbStatus = "DISCONNECTED"
			status = "DOWN"
			statusCode = http.StatusInternalServerError
		} else if sqlDB, err := core.DB.DB(); err != nil || sqlDB.Ping() != nil {
			dbStatus = "ERROR"
			status = "DOWN"
			statusCode = http.StatusInternalServerError
		}

		redisStatus := "OK"
		if core.RedisClient == nil || core.RedisClient.Ping(context.Background()).Err() != nil {
			redisStatus = "DISCONNECTED"
		}

		c.JSON(statusCode, gin.H{
			"status":  status,
			"service": serviceName,
			"time":    time.Now().Format(time.RFC3339),
			"components": gin.H{
				"database": dbStatus,
				"redis":    redisStatus,
			},
		})
	})
}

func serviceAddr(defaultPort int) string {
	if port := os.Getenv("PORT"); port != "" {
		return ":" + port
	}
	if port := os.Getenv("GOSHOP_SERVICE_PORT"); port != "" {
		return ":" + port
	}
	if defaultPort <= 0 {
		defaultPort = config.GlobalConfig.Server.Port
	}
	return fmt.Sprintf(":%d", defaultPort)
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	if len(os.Args) > 1 {
		if _, err := os.Stat(os.Args[1]); err == nil {
			return os.Args[1]
		}
	}
	return fallback
}

func validateServiceConfig(opts ServiceOptions, cfg *config.Config) error {
	if opts.DefaultPort <= 0 && cfg.Server.Port <= 0 {
		return fmt.Errorf("service port is required")
	}
	if cfg.Redis.Addr == "" {
		return fmt.Errorf("redis.addr is required")
	}
	if cfg.NATS.URL == "" {
		return fmt.Errorf("nats.url is required")
	}
	return nil
}

func startsLocalOutboxPublisher(serviceName string) bool {
	switch serviceName {
	case "goshop-order-service", "goshop-payment-service", "goshop-aftersale-service":
		return true
	default:
		return false
	}
}

func EnvInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
