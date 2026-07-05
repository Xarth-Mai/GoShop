package core

import (
	"fmt"
	"time"

	"GoShop/config"
	"GoShop/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	DB        *gorm.DB // 主库（写与读）
	ReplicaDB *gorm.DB // 从库（仅读）
)

// InitDB 初始化当前微服务的独立数据库连接。
func InitDB(serviceName string) error {
	var err error
	cfg := config.GlobalConfig.Database

	if serviceName == "" {
		return fmt.Errorf("service name is required for database bootstrap")
	}
	dsn, ok := cfg.Services[serviceName]
	if !ok || dsn == "" {
		return fmt.Errorf("database.services.%s is required", serviceName)
	}

	DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err == nil {
		if sqlDB, pingErr := DB.DB(); pingErr == nil {
			err = sqlDB.Ping()
		} else {
			err = pingErr
		}
	}
	if err != nil {
		return err
	}

	migrateModels := migrationModelsForService(serviceName)
	if len(migrateModels) == 0 {
		return fmt.Errorf("no migration models registered for %s", serviceName)
	}

	if serviceName == "goshop-cart-service" {
		if err = models.CleanupDuplicateCartItems(DB); err != nil {
			return err
		}
	}
	if err = DB.AutoMigrate(migrateModels...); err != nil {
		return err
	}

	if serviceName == "goshop-order-service" {
		if err := migrateLegacyOrderStatuses(DB); err != nil {
			return err
		}
	}
	if serviceName == "goshop-product-service" {
		if err := migrateProductSearchVector(DB); err != nil {
			return err
		}
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetime) * time.Second)

	ReplicaDB = DB

	return nil
}

// migrationModelsForService keeps table ownership in one place.
func migrationModelsForService(serviceName string) []interface{} {
	switch serviceName {
	case "goshop-user-service":
		return []interface{}{&models.User{}, &models.Address{}, &models.Role{}, &models.Permission{}, &models.RolePermission{}}
	case "goshop-product-service":
		return []interface{}{
			&models.Category{}, &models.Spu{}, &models.Sku{}, &models.ProductReview{},
			&models.Role{}, &models.Permission{}, &models.RolePermission{},
		}
	case "goshop-inventory-service":
		return []interface{}{&models.SkuInventory{}, &models.InventoryReservation{}, &models.InventoryJournal{}, &models.InventoryRestockCredential{}, &models.InboxEvent{}}
	case "goshop-promotion-service":
		return []interface{}{&models.Coupon{}, &models.UserCoupon{}, &models.InboxEvent{}}
	case "goshop-order-service":
		return []interface{}{
			&models.Order{}, &models.OrderItem{}, &models.OrderPromotionAllocation{},
			&models.OrderStateLog{}, &models.DeadLetterOrder{}, &models.InboxEvent{}, &models.OutboxEvent{},
			&models.ShippingTemplate{}, &models.ShippingTemplateRegion{},
			&models.Role{}, &models.Permission{}, &models.RolePermission{},
		}
	case "goshop-payment-service":
		return []interface{}{
			&models.PaymentOrder{}, &models.PaymentTransaction{}, &models.InboxEvent{}, &models.OutboxEvent{},
			&models.Role{}, &models.Permission{}, &models.RolePermission{},
		}
	case "goshop-aftersale-service":
		return []interface{}{
			&models.AfterSaleOrder{}, &models.AfterSaleItem{}, &models.RefundOrder{},
			&models.AccountingEntry{}, &models.InboxEvent{}, &models.OutboxEvent{},
			&models.Role{}, &models.Permission{}, &models.RolePermission{},
		}
	case "goshop-cart-service":
		return []interface{}{&models.CartItem{}}
	case "goshop-scheduler-service":
		return []interface{}{&models.DeadLetterOrder{}}
	default:
		return nil
	}
}

func migrateProductSearchVector(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" {
		return nil
	}
	statements := []string{
		"ALTER TABLE spus ADD COLUMN IF NOT EXISTS search_vector tsvector GENERATED ALWAYS AS (to_tsvector('simple', coalesce(name,'') || ' ' || coalesce(subtitle,''))) STORED",
		"CREATE INDEX IF NOT EXISTS idx_spus_search ON spus USING GIN(search_vector)",
	}
	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migrateLegacyOrderStatuses(db *gorm.DB) error {
	statements := []string{
		"UPDATE orders SET status = 10, pay_status = 0, after_sale_status = 0 WHERE status = 1",
		"UPDATE orders SET status = 20, pay_status = 20, after_sale_status = 0 WHERE status = 2",
		"UPDATE orders SET status = 60 WHERE status = 3",
		"UPDATE orders SET status = 110, pay_status = 20, after_sale_status = 10 WHERE status = 4",
		"UPDATE orders SET status = 120, pay_status = 40, after_sale_status = 70 WHERE status = 5",
		"UPDATE orders SET status = 130, pay_status = 20, after_sale_status = 30 WHERE status = 6",
	}
	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
