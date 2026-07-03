package core

import (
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

// InitDB 初始化数据库连接（支持主从读写分离与微服务多库隔离）
func InitDB(serviceName string) error {
	var err error
	cfg := config.GlobalConfig.Database

	dsn := cfg.Master
	// 容错自愈：如果配置了微服务专有连接，先尝试使用专有连接
	if serviceName != "" && cfg.Services != nil && cfg.Services[serviceName] != "" {
		dsn = cfg.Services[serviceName]
	}

	// 初始化主库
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
		// 降级策略：如果微服务专属库未建立（如本地单库调试），自动降级回退到 master 共享大库
		DB, err = gorm.Open(postgres.Open(cfg.Master), &gorm.Config{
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
	}

	migrateModels := migrationModelsForService(serviceName)

	if len(migrateModels) > 0 {
		switch serviceName {
		case "", "goshop-cart-service":
			if err = models.CleanupDuplicateCartItems(DB); err != nil {
				return err
			}
		}
		if err = DB.AutoMigrate(migrateModels...); err != nil {
			return err
		}
	}

	switch serviceName {
	case "", "goshop-order-service":
		if err := migrateLegacyOrderStatuses(DB); err != nil {
			return err
		}
	}
	switch serviceName {
	case "", "goshop-product-service":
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

	// 如果配置了从库，则初始化从库连接
	if cfg.Replica != "" && cfg.Replica != cfg.Master {
		ReplicaDB, err = gorm.Open(postgres.Open(cfg.Replica), &gorm.Config{
			DisableForeignKeyConstraintWhenMigrating: true,
		})
		if err != nil {
			return err
		}
		sqlReplicaDB, err := ReplicaDB.DB()
		if err != nil {
			return err
		}
		sqlReplicaDB.SetMaxIdleConns(cfg.MaxIdleConns)
		sqlReplicaDB.SetMaxOpenConns(cfg.MaxOpenConns)
		sqlReplicaDB.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetime) * time.Second)
	} else {
		// 没有独立的从库，则直接复用主库
		ReplicaDB = DB
	}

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
		return []interface{}{&models.SkuInventory{}, &models.InventoryReservation{}, &models.InventoryJournal{}, &models.InboxEvent{}}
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
		// 兜底（空服务名，如单体运行/测试），进行全量 Model 自动迁移，保持向下兼容
		return []interface{}{
			&models.User{}, &models.Category{}, &models.Spu{}, &models.Sku{},
			&models.Order{}, &models.OrderItem{}, &models.OrderPromotionAllocation{},
			&models.OrderStateLog{}, &models.PaymentOrder{}, &models.PaymentTransaction{},
			&models.RefundOrder{}, &models.AccountingEntry{}, &models.AfterSaleOrder{},
			&models.AfterSaleItem{}, &models.SkuInventory{}, &models.InventoryReservation{},
			&models.InventoryJournal{}, &models.OutboxEvent{}, &models.InboxEvent{},
			&models.Address{}, &models.Coupon{}, &models.UserCoupon{}, &models.CartItem{},
			&models.DeadLetterOrder{}, &models.ShippingTemplate{}, &models.ShippingTemplateRegion{},
			&models.ProductReview{}, &models.Role{}, &models.Permission{}, &models.RolePermission{},
		}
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
