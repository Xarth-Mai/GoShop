package main

import (
	"GoShop/handlers"
	"GoShop/internal/app"
)

func main() {
	app.RunService(app.ServiceOptions{
		Name:            "goshop-payment-service",
		DefaultPort:     app.EnvInt("GOSHOP_PAYMENT_PORT", 8106),
		DefaultGRPCPort: app.EnvInt("GOSHOP_PAYMENT_GRPC_PORT", 9106),
		Register:        handlers.RegisterPaymentServiceRoutes,
	})
}
