package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"GoShop/config"
	"GoShop/core"
	"GoShop/internal/grpcserver"
	"GoShop/internal/outbox"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type ServiceOptions struct {
	Name            string
	DefaultPort     int
	DefaultGRPCPort int
	Background      func(ctx context.Context)
	Register        func(*gin.Engine)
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
	r.Use(gin.Logger(), gin.Recovery(), core.RequestIDMiddleware(), core.MetricsMiddleware(), core.NoStoreAPIMiddleware())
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
	grpcAddr, grpcEnabled := serviceGRPCAddr(opts.DefaultGRPCPort)
	var grpcSrv *grpc.Server
	var grpcLis net.Listener
	if grpcEnabled {
		var err error
		grpcLis, err = net.Listen("tcp", grpcAddr)
		if err != nil {
			core.Logger.Fatal("gRPC 监听失败", zap.String("service", opts.Name), zap.String("addr", grpcAddr), zap.Error(err))
		}
		grpcSrv = newGRPCServer(opts.Name)
	}

	go func() {
		core.Logger.Info("GoShop service starting", zap.String("service", opts.Name), zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			core.Logger.Fatal("服务启动失败", zap.String("service", opts.Name), zap.Error(err))
		}
	}()
	if grpcSrv != nil {
		go func() {
			core.Logger.Info("GoShop gRPC service starting", zap.String("service", opts.Name), zap.String("addr", grpcAddr))
			if err := grpcSrv.Serve(grpcLis); err != nil && err != grpc.ErrServerStopped {
				core.Logger.Fatal("gRPC 服务启动失败", zap.String("service", opts.Name), zap.Error(err))
			}
		}()
	} else {
		core.Logger.Info("GoShop gRPC service disabled", zap.String("service", opts.Name))
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	core.Logger.Info("Shutting down service...", zap.String("service", opts.Name))

	rootCancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if grpcSrv != nil {
		gracefulStopGRPC(shutdownCtx, grpcSrv)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		core.Logger.Fatal("Server forced to shutdown", zap.String("service", opts.Name), zap.Error(err))
	}
	core.Logger.Info("Service exited gracefully", zap.String("service", opts.Name))
}

func newGRPCServer(serviceName string) *grpc.Server {
	s := grpc.NewServer(grpc.UnaryInterceptor(core.InternalUnaryServerInterceptor()))
	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(s, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	if grpcserver.RegisterGeneratedService(s, serviceName) {
		healthServer.SetServingStatus(serviceName, healthpb.HealthCheckResponse_SERVING)
	}
	return s
}

func gracefulStopGRPC(ctx context.Context, s *grpc.Server) {
	done := make(chan struct{})
	go func() {
		s.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		s.Stop()
		<-done
	}
}

func registerHealth(r *gin.Engine, serviceName string) {
	r.GET("/health", func(c *gin.Context) {
		status := "UP"
		statusCode := http.StatusOK

		dbStatus := databaseStatus(c.Request.Context())
		if dbStatus != "OK" {
			status = "DOWN"
			statusCode = http.StatusInternalServerError
		}

		c.JSON(statusCode, gin.H{
			"status":  status,
			"service": serviceName,
			"time":    time.Now().Format(time.RFC3339),
			"components": gin.H{
				"database": dbStatus,
				"redis":    redisStatus(c.Request.Context()),
			},
		})
	})

	r.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()

		components := gin.H{
			"database": databaseStatus(ctx),
			"redis":    redisStatus(ctx),
			"nats":     natsStatus(),
		}
		status := "READY"
		statusCode := http.StatusOK
		for _, key := range []string{"database", "redis", "nats"} {
			if components[key] != "OK" {
				status = "NOT_READY"
				statusCode = http.StatusServiceUnavailable
				break
			}
		}

		c.JSON(statusCode, gin.H{
			"status":     status,
			"service":    serviceName,
			"time":       time.Now().Format(time.RFC3339),
			"components": components,
		})
	})
}

func databaseStatus(ctx context.Context) string {
	if core.DB == nil {
		return "DISCONNECTED"
	}
	sqlDB, err := core.DB.DB()
	if err != nil || sqlDB.PingContext(ctx) != nil {
		return "ERROR"
	}
	return "OK"
}

func redisStatus(ctx context.Context) string {
	if core.RedisClient == nil || core.RedisClient.Ping(ctx).Err() != nil {
		return "DISCONNECTED"
	}
	return "OK"
}

func natsStatus() string {
	if core.NATSConn == nil || !core.NATSConn.IsConnected() {
		return "DISCONNECTED"
	}
	return "OK"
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

func serviceGRPCAddr(defaultPort int) (string, bool) {
	if port := os.Getenv("GOSHOP_GRPC_PORT"); port != "" {
		if port == "0" {
			return "", false
		}
		return ":" + port, true
	}
	if defaultPort <= 0 && config.GlobalConfig != nil {
		defaultPort = config.GlobalConfig.Server.GRPCPort
	}
	if defaultPort <= 0 {
		return "", false
	}
	return fmt.Sprintf(":%d", defaultPort), true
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
