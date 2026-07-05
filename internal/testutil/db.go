package testutil

import (
	"testing"

	"GoShop/core"
	"GoShop/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func SetupTestDB(t *testing.T) *gorm.DB {
	t.Setenv("GOSHOP_FORCE_INTERNAL_FALLBACK", "1")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to connect database: %v", err)
	}

	err = db.AutoMigrate(
		&models.User{},
		&models.Address{},
		&models.CartItem{}, // 补充 CartItem 迁移
		&models.Coupon{},
		&models.UserCoupon{},
		&models.Sku{},
		&models.Spu{},
		&models.Category{},
		&models.SkuInventory{},
		&models.InventoryReservation{},
		&models.InventoryJournal{},
		&models.InventoryRestockCredential{},
		&models.OutboxEvent{},
		&models.InboxEvent{},
		&models.Order{},
		&models.OrderItem{},
		&models.OrderPromotionAllocation{},
		&models.OrderStateLog{},
		&models.PaymentOrder{},
		&models.PaymentTransaction{},
		&models.RefundOrder{},
		&models.AccountingEntry{},
		&models.AfterSaleOrder{},
		&models.AfterSaleItem{},
		&models.DeadLetterOrder{},
		&models.ShippingTemplate{},
		&models.ShippingTemplateRegion{},
		&models.ProductReview{},
		&models.Role{},
		&models.Permission{},
		&models.RolePermission{},
	)
	if err != nil {
		t.Fatalf("Failed to auto migrate: %v", err)
	}

	if err := models.SeedServiceData(db, ""); err != nil {
		t.Fatalf("Failed to seed data: %v", err)
	}

	// 绑定单元测试临时数据库连接至 core.DB，实现微服务客户端本地 fallback 连通性
	core.DB = db

	return db
}
