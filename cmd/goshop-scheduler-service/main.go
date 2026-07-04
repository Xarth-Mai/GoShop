package main

import (
	"context"
	"time"

	"GoShop/handlers"
	"GoShop/internal/app"
)

func main() {
	app.RunService(app.ServiceOptions{
		Name:            "goshop-scheduler-service",
		DefaultPort:     app.EnvInt("GOSHOP_SCHEDULER_PORT", 8109),
		DefaultGRPCPort: app.EnvInt("GOSHOP_SCHEDULER_GRPC_PORT", 9109),
		Background:      startBackgroundWorkers,
	})
}

func startBackgroundWorkers(ctx context.Context) {
	time.Sleep(100 * time.Millisecond)
	go handlers.StartReliableDelayQueueWorker(ctx)
	go handlers.SweepAutoConfirmReceive(ctx)
}
