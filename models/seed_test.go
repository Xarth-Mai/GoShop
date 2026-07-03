package models

import (
	"testing"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func openSeedTestDB(t *testing.T, models ...interface{}) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

func TestSeedProductCatalogDoesNotRequireUserTables(t *testing.T) {
	db := openSeedTestDB(t, &Category{}, &Spu{}, &Sku{}, &Role{}, &Permission{}, &RolePermission{})
	if err := SeedServiceData(db, "goshop-product-service"); err != nil {
		t.Fatalf("seed product service data: %v", err)
	}

	var categoryCount, spuCount, skuCount int64
	db.Model(&Category{}).Count(&categoryCount)
	db.Model(&Spu{}).Count(&spuCount)
	db.Model(&Sku{}).Count(&skuCount)
	if categoryCount != 10 || spuCount != 17 || skuCount != 36 {
		t.Fatalf("unexpected catalog counts categories=%d spus=%d skus=%d", categoryCount, spuCount, skuCount)
	}
}

func TestSeedPromotionDoesNotRequireUserTablesAndIsIdempotent(t *testing.T) {
	db := openSeedTestDB(t, &Coupon{}, &UserCoupon{})
	for i := 0; i < 2; i++ {
		if err := SeedServiceData(db, "goshop-promotion-service"); err != nil {
			t.Fatalf("seed promotion service data: %v", err)
		}
	}

	var couponCount, userCouponCount int64
	db.Model(&Coupon{}).Count(&couponCount)
	db.Model(&UserCoupon{}).Where("user_id = ?", 1).Count(&userCouponCount)
	if couponCount != 4 || userCouponCount != 3 {
		t.Fatalf("unexpected promotion counts coupons=%d userCoupons=%d", couponCount, userCouponCount)
	}
}

func TestSeedUserPasswordMatchesDocumentedPassword(t *testing.T) {
	db := openSeedTestDB(t, &User{}, &Address{}, &Role{}, &Permission{}, &RolePermission{})
	if err := SeedServiceData(db, "goshop-user-service"); err != nil {
		t.Fatalf("seed user service data: %v", err)
	}

	var user User
	if err := db.First(&user, "username = ?", "test_user").Error; err != nil {
		t.Fatalf("find test user: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("123456")); err != nil {
		t.Fatalf("seeded test_user password does not match 123456: %v", err)
	}
}

func TestSeedInventoryDoesNotRequireSkuTable(t *testing.T) {
	db := openSeedTestDB(t, &SkuInventory{})
	if err := SeedServiceData(db, "goshop-inventory-service"); err != nil {
		t.Fatalf("seed inventory service data: %v", err)
	}

	var inventoryCount int64
	db.Model(&SkuInventory{}).Count(&inventoryCount)
	if inventoryCount != 36 {
		t.Fatalf("expected 36 inventory rows, got %d", inventoryCount)
	}
}

func TestCleanupDuplicateCartItemsKeepsNewestWithMaxQuantity(t *testing.T) {
	db := openSeedTestDB(t)
	if err := db.Exec(`
		CREATE TABLE cart_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			sku_id INTEGER NOT NULL,
			quantity INTEGER NOT NULL,
			created_at DATETIME,
			updated_at DATETIME
		)
	`).Error; err != nil {
		t.Fatalf("create cart_items: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO cart_items (user_id, sku_id, quantity) VALUES
		(1, 2, 3),
		(1, 2, 9),
		(1, 2, 4),
		(1, 3, 5)
	`).Error; err != nil {
		t.Fatalf("insert cart_items: %v", err)
	}

	if err := CleanupDuplicateCartItems(db); err != nil {
		t.Fatalf("cleanup duplicate cart items: %v", err)
	}

	var items []CartItem
	if err := db.Order("sku_id").Find(&items).Error; err != nil {
		t.Fatalf("find cart_items: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 cart rows, got %d", len(items))
	}
	if items[0].ID != 3 || items[0].Quantity != 9 {
		t.Fatalf("duplicate cleanup kept %+v, want id=3 quantity=9", items[0])
	}
	if items[1].SkuID != 3 || items[1].Quantity != 5 {
		t.Fatalf("unexpected untouched row: %+v", items[1])
	}
}
