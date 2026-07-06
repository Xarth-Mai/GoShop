package testutil

import (
	"strings"
	"testing"

	"GoShop/core"
	"GoShop/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func SetupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open("file:"+sqliteName(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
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

	core.DB = db
	core.ReplicaDB = db
	startTestGRPCServices(t, db)

	return db
}

func sqliteName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, "goshop_"+name)
}
