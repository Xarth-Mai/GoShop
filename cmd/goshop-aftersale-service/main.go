package main

import (
	"GoShop/handlers"
	"GoShop/internal/app"
)

func main() {
	app.RunService(app.ServiceOptions{
		Name:            "goshop-aftersale-service",
		DefaultPort:     app.EnvInt("GOSHOP_AFTERSALE_PORT", 8107),
		DefaultGRPCPort: app.EnvInt("GOSHOP_AFTERSALE_GRPC_PORT", 9107),
		Register:        handlers.RegisterAfterSaleServiceRoutes,
	})
}
