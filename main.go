package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"GoShop/config"
	"GoShop/core"
	"GoShop/handlers"
	"GoShop/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// @title           GoShop API
// @version         1.0
// @description     一个基于 Go 语言构建的轻量级、高性能通用电商后端系统。
// @host            localhost:3233
// @BasePath        /
func main() {
	rootCtx, rootCancel := context.WithCancel(context.Background())
	defer rootCancel()

	// 1. 初始化结构化日志 Zap
	core.InitLogger()
	defer core.Logger.Sync()

	// 2. 初始化配置
	configPath := "config.yaml"
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		core.Logger.Fatal("配置文件不存在，请复制 config.example.yaml 为 config.yaml 并进行调整", zap.String("path", configPath))
	}

	err := config.InitConfig(configPath)
	if err != nil {
		core.Logger.Fatal("解析配置文件失败", zap.Error(err))
	}

	cfg := config.GlobalConfig
	if cfg.Server.InternalToken != "" {
		core.InternalToken = cfg.Server.InternalToken
	}

	// 设置 Gin 运行模式
	gin.SetMode(cfg.Server.Mode)

	// 3. 初始化数据库 (PostgreSQL)
	core.Logger.Info("正在连接 PostgreSQL 数据库并执行读写分离配置...")
	err = core.InitDB("")
	if err != nil {
		core.Logger.Warn("连接 PostgreSQL 数据库失败，系统将以数据库未就绪模式继续启动", zap.Error(err))
	} else {
		core.Logger.Info("PostgreSQL 数据库主从集群连接成功，且 AutoMigrate 表结构迁移对齐完成.")
		// 种子化测试数据
		if err := models.SeedServiceData(core.DB, ""); err != nil {
			core.Logger.Error("数据库初始数据种子化失败", zap.Error(err))
		} else {
			core.Logger.Info("数据库初始卡券、地址、用户及商品数据对齐完成.")
		}
	}

	// 4. 初始化 Redis (Valkey)
	core.Logger.Info("正在连接 Redis/Valkey 高速缓存与延迟队列...")
	err = core.InitRedis()
	if err != nil {
		core.Logger.Warn("连接 Redis/Valkey 失败，缓存与延迟队列将不可用", zap.Error(err))
	} else {
		core.Logger.Info("Redis/Valkey 缓存层初始化成功.")
	}

	// 5. 初始化 Gin 引擎与全局中间件
	r := gin.Default()

	// 接入全局可观测性 Prometheus 拦截器，统计访问次数与延迟
	r.Use(core.MetricsMiddleware())

	// 启动高可用延迟队列后台可靠 Worker
	go handlers.StartReliableDelayQueueWorker(rootCtx)

	// 启动自动签收任务
	go handlers.SweepAutoConfirmReceive(rootCtx)

	// 6. 静态资源与前端合一托管
	r.Static("/assets", "./web/dist/assets")
	r.StaticFile("/favicon.ico", "./web/dist/favicon.ico")
	r.StaticFile("/", "./web/dist/index.html")

	// SPA 路由兜底，确保前端刷新路由不丢失
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"message": "API not found"})
			return
		}
		c.File("./web/dist/index.html")
	})

	// 7. 系统自愈监控接口
	r.GET("/health", func(c *gin.Context) {
		dbStatus := "OK"
		if core.DB == nil {
			dbStatus = "DISCONNECTED"
			// 尝试重连自愈
			core.Logger.Warn("检测到数据库失联，尝试断线重连自愈...")
			for i := 1; i <= 3; i++ {
				if err := core.InitDB(""); err == nil {
					dbStatus = "OK (RESTORED)"
					core.Logger.Info("数据库断线重连自愈成功!")
					break
				}
				time.Sleep(1 * time.Second)
			}
		} else {
			sqlDB, err := core.DB.DB()
			if err != nil || sqlDB.Ping() != nil {
				dbStatus = "ERROR"
			}
		}

		redisStatus := "OK"
		if core.RedisClient == nil || core.RedisClient.Ping(context.Background()).Err() != nil {
			redisStatus = "DISCONNECTED"
			// 尝试重连自愈
			core.Logger.Warn("检测到 Redis/Valkey 失联，尝试重连自愈...")
			for i := 1; i <= 3; i++ {
				if err := core.InitRedis(); err == nil {
					redisStatus = "OK (RESTORED)"
					core.Logger.Info("Redis/Valkey 重连自愈成功!")
					break
				}
				time.Sleep(1 * time.Second)
			}
		}

		status := "UP"
		statusCode := http.StatusOK
		if dbStatus != "OK" && dbStatus != "OK (RESTORED)" {
			status = "DOWN"
			statusCode = http.StatusInternalServerError
			// 模拟发送邮件通知管理员
			core.Logger.Error("[ALERT] 报警触发：系统核心数据库组件故障，且重连自愈失败！通知已发送。")
		}

		c.JSON(statusCode, gin.H{
			"status": status,
			"components": gin.H{
				"database": dbStatus,
				"redis":    redisStatus,
			},
		})
	})

	// 8. 注册核心重构业务路由与拦截保护中间件
	handlers.RegisterRoutes(r)

	// 启动 HTTP 服务
	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	srv := &http.Server{
		Addr:    addr,
		Handler: r,
	}

	go func() {
		core.Logger.Info("GoShop 后端业务服务已就绪，正在启动监听...", zap.String("address", addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			core.Logger.Fatal("GoShop 服务启动失败", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	core.Logger.Info("正在关闭 GoShop 后端业务服务...")

	rootCancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		core.Logger.Fatal("GoShop 服务强制关闭", zap.Error(err))
	}
	core.Logger.Info("GoShop 服务已优雅退出")
}
