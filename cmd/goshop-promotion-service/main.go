package main

import (
	"GoShop/handlers"
	"GoShop/internal/app"
)

func main() {
	app.RunService(app.ServiceOptions{
		Name:            "goshop-promotion-service",
		DefaultPort:     app.EnvInt("GOSHOP_PROMOTION_PORT", 8104),
		DefaultGRPCPort: app.EnvInt("GOSHOP_PROMOTION_GRPC_PORT", 9104),
		Register:        handlers.RegisterPromotionServiceRoutes,
		Background:      handlers.RegisterPromotionServiceSubscribers,
	})
}
