package handlers

import (
	"GoShop/core"

	"github.com/gin-gonic/gin"
)

func protectedAPI(r *gin.Engine) *gin.RouterGroup {
	protected := r.Group("/api")
	protected.Use(core.AuthMiddleware(), core.RateLimitMiddleware(), core.SignAuthMiddleware())
	return protected
}

func RegisterUserServiceRoutes(r *gin.Engine) {
	api := r.Group("/api")
	auth := api.Group("/auth")
	auth.Use(core.RateLimitMiddleware())
	auth.GET("/sign-key", SignKey)
	auth.POST("/register", Register)
	auth.POST("/login", Login)
	auth.POST("/refresh", Refresh)

	protected := protectedAPI(r)
	protected.GET("/user/profile", GetProfile)
	protected.PUT("/user/profile", UpdateProfile)
	protected.GET("/addresses", GetAddresses)
	protected.POST("/addresses", SaveAddress)
	protected.DELETE("/addresses/:id", DeleteAddress)
	protected.PUT("/addresses/:id/default", SetDefaultAddress)

	admin := protected.Group("/admin")
	admin.Use(core.AdminRequiredMiddleware())
	admin.GET("/users", core.PermissionRequiredMiddleware("users:read"), AdminGetUsers)
	admin.PUT("/users/:id/status", core.PermissionRequiredMiddleware("users:write"), AdminUpdateUserStatus)

	RegisterInternalRoutes(r)
}

func RegisterProductServiceRoutes(r *gin.Engine) {
	api := r.Group("/api")
	api.GET("/categories", GetCategories)
	api.GET("/categories/tree", GetCategoriesTree)
	api.GET("/products", GetProducts)
	api.GET("/products/:id", GetProduct)
	api.GET("/products/:id/reviews", GetProductReviews)

	protected := protectedAPI(r)
	protected.POST("/reviews", CreateReview)

	admin := protected.Group("/admin")
	admin.Use(core.AdminRequiredMiddleware())
	admin.GET("/products", core.PermissionRequiredMiddleware("products:write"), AdminGetProducts)
	admin.POST("/products", core.PermissionRequiredMiddleware("products:write"), AdminCreateProduct)
	admin.PUT("/products/:id", core.PermissionRequiredMiddleware("products:write"), AdminUpdateProduct)
	admin.PUT("/products/:id/status", core.PermissionRequiredMiddleware("products:write"), AdminToggleProductStatus)
	admin.POST("/products/:id/skus", core.PermissionRequiredMiddleware("products:write"), AdminAddSku)
	admin.PUT("/skus/:id", core.PermissionRequiredMiddleware("products:write"), AdminUpdateSku)
	admin.GET("/reviews", core.PermissionRequiredMiddleware("reviews:moderate"), AdminGetReviews)
	admin.PUT("/reviews/:id/status", core.PermissionRequiredMiddleware("reviews:moderate"), AdminUpdateReviewStatus)
	admin.DELETE("/reviews/:id", core.PermissionRequiredMiddleware("reviews:moderate"), AdminDeleteReview)

	RegisterInternalRoutes(r)
}

func RegisterCartServiceRoutes(r *gin.Engine) {
	protected := protectedAPI(r)
	protected.GET("/cart", GetCart)
	protected.POST("/cart", AddOrUpdateCart)
	protected.DELETE("/cart/:skuId", RemoveFromCart)
	protected.POST("/cart/sync", SyncCart)

	RegisterInternalRoutes(r)
}

func RegisterPromotionServiceRoutes(r *gin.Engine) {
	api := r.Group("/api")
	api.GET("/coupons", GetCoupons)

	protected := protectedAPI(r)
	protected.GET("/user-coupons", GetUserCoupons)
	protected.POST("/user-coupons/receive", ReceiveCoupon)

	RegisterInternalRoutes(r)
}

func RegisterOrderServiceRoutes(r *gin.Engine) {
	protected := protectedAPI(r)
	protected.POST("/checkout/preview", PreviewCheckout)
	protected.POST("/orders", CreateOrder)
	protected.GET("/orders", GetOrders)
	protected.GET("/orders/:id", GetOrderDetail)
	protected.POST("/seckill", Seckill)
	protected.POST("/orders/:id/confirm-receive", ConfirmReceive)

	admin := protected.Group("/admin")
	admin.Use(core.AdminRequiredMiddleware())
	admin.POST("/orders/:id/ship", core.PermissionRequiredMiddleware("orders:write"), ShipOrder)
	admin.GET("/orders", core.PermissionRequiredMiddleware("orders:write"), AdminGetOrders)
	admin.GET("/orders/:id", core.PermissionRequiredMiddleware("orders:write"), AdminGetOrderDetail)
	admin.GET("/dashboard/stats", core.PermissionRequiredMiddleware("finance:read"), AdminGetDashboardStats)
	admin.GET("/engine/metrics", GetMetrics)

	r.GET("/api/metrics", GetMetrics)

	RegisterInternalRoutes(r)
}

func RegisterPaymentServiceRoutes(r *gin.Engine) {
	r.POST("/api/payments/callback/mock", MockPaymentCallback)

	protected := protectedAPI(r)
	protected.POST("/payments", CreatePayment)
	protected.GET("/payments/:id", GetPayment)
	protected.POST("/pay", PayOrder)

	admin := protected.Group("/admin")
	admin.Use(core.AdminRequiredMiddleware())
	admin.GET("/finance/reconciliation", core.PermissionRequiredMiddleware("finance:read"), AdminGetReconciliationRecords)

	RegisterInternalRoutes(r)
}

func RegisterAfterSaleServiceRoutes(r *gin.Engine) {
	protected := protectedAPI(r)
	protected.POST("/orders/:id/refund", ApplyRefund)

	admin := protected.Group("/admin")
	admin.Use(core.AdminRequiredMiddleware())
	admin.GET("/refunds", core.PermissionRequiredMiddleware("orders:write"), AdminGetRefunds)
	admin.POST("/orders/:id/refund/audit", core.PermissionRequiredMiddleware("orders:write"), AuditRefund)

	RegisterInternalRoutes(r)
}

func RegisterInventoryServiceRoutes(r *gin.Engine) {
	protected := protectedAPI(r)
	protected.POST("/seckill", Seckill)

	RegisterInternalRoutes(r)
}
