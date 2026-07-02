package models

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const SeedTestUserPasswordHash = "$2a$10$jsyjKfwWcrG/7lnKRYA75.sgLsRQPMc.qtLE0NW.VgLuoYNGTOA7u" // 123456

func SeedServiceData(db *gorm.DB, serviceName string) error {
	switch serviceName {
	case "goshop-user-service":
		userID, err := SeedUserData(db)
		if err != nil {
			return err
		}
		if err := SeedAddressData(db, userID); err != nil {
			return err
		}
		return SeedRBACData(db)
	case "goshop-product-service":
		if err := SeedProductCatalog(db); err != nil {
			return err
		}
		return SeedRBACData(db)
	case "goshop-inventory-service":
		return SeedInventoryData(db)
	case "goshop-promotion-service":
		return SeedPromotionData(db, 1)
	case "goshop-order-service":
		if err := SeedShippingData(db); err != nil {
			return err
		}
		return SeedRBACData(db)
	case "goshop-payment-service", "goshop-aftersale-service":
		return SeedRBACData(db)
	case "":
		userID, err := SeedUserData(db)
		if err != nil {
			return err
		}
		if err := SeedProductCatalog(db); err != nil {
			return err
		}
		if err := SeedPromotionData(db, userID); err != nil {
			return err
		}
		if err := SeedAddressData(db, userID); err != nil {
			return err
		}
		if err := SeedShippingData(db); err != nil {
			return err
		}
		if err := SeedInventoryData(db); err != nil {
			return err
		}
		return SeedRBACData(db)
	default:
		return nil
	}
}

func SeedShippingData(db *gorm.DB) error {
	template := ShippingTemplate{
		ID:            1,
		Name:          "默认运费模板",
		FreeThreshold: 9900,
		BaseWeightG:   1000,
		BasePrice:     1000,
		ExtraWeightG:  1000,
		ExtraPrice:    500,
	}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&template).Error; err != nil {
		return err
	}

	regions := []ShippingTemplateRegion{
		{ID: 1, TemplateID: 1, Province: "新疆", ExtraFee: 1500},
		{ID: 2, TemplateID: 1, Province: "西藏", ExtraFee: 1500},
	}
	for _, region := range regions {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&region).Error; err != nil {
			return err
		}
	}
	return nil
}

func SeedUserData(db *gorm.DB) (uint, error) {
	if err := SeedRBACData(db); err != nil {
		return 0, err
	}

	var testUser User
	err := db.Where("username = ?", "test_user").First(&testUser).Error
	if err == gorm.ErrRecordNotFound {
		testUser = User{
			Username:     "test_user",
			PasswordHash: SeedTestUserPasswordHash,
			Email:        "test@example.com",
			Role:         UserRoleUser,
		}
		if err := db.Create(&testUser).Error; err != nil {
			return 0, err
		}
	} else if err != nil {
		return 0, err
	}

	var adminUser User
	err = db.Where("username = ?", "admin_user").First(&adminUser).Error
	if err == gorm.ErrRecordNotFound {
		adminUser = User{
			Username:     "admin_user",
			PasswordHash: SeedTestUserPasswordHash,
			Email:        "admin@example.com",
			Role:         UserRoleAdmin,
		}
		if err := db.Create(&adminUser).Error; err != nil {
			return 0, err
		}
	}

	var operatorUser User
	err = db.Where("username = ?", "operator_user").First(&operatorUser).Error
	if err == gorm.ErrRecordNotFound {
		operatorUser = User{
			Username:     "operator_user",
			PasswordHash: SeedTestUserPasswordHash,
			Email:        "operator@example.com",
			Role:         "operator",
		}
		if err := db.Create(&operatorUser).Error; err != nil {
			return 0, err
		}
	}

	return testUser.ID, nil
}

func SeedProductCatalog(db *gorm.DB) error {
	categories := []Category{
		{ID: 1, Name: "智能手机", SortOrder: 1, ParentID: 0},
		{ID: 2, Name: "笔记本", SortOrder: 2, ParentID: 0},
		{ID: 3, Name: "穿戴数码", SortOrder: 3, ParentID: 0},
		{ID: 4, Name: "智能平板", SortOrder: 4, ParentID: 0},

		{ID: 5, Name: "5G 手机", SortOrder: 1, ParentID: 1},
		{ID: 6, Name: "折叠屏", SortOrder: 2, ParentID: 1},
		{ID: 7, Name: "轻薄本", SortOrder: 1, ParentID: 2},
		{ID: 8, Name: "游戏本", SortOrder: 2, ParentID: 2},
	}
	for _, category := range categories {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&category).Error; err != nil {
			return err
		}
	}

	spus := []Spu{
		{
			ID:          1,
			CategoryID:  1,
			Name:        "Claude Phone 1",
			Subtitle:    "懂你的思考伙伴，掌上轻量体验",
			Description: "Claude Phone 1 采用极简设计与温暖配色。搭载端侧小模型，无论是日常事务处理还是深度人机对话，都是您最得力的助手。",
			MainImage:   "https://images.unsplash.com/photo-1511707171634-5f897ff02aa9?auto=format&fit=crop&w=800&q=80",
			Images:      `["https://images.unsplash.com/photo-1511707171634-5f897ff02aa9"]`,
			DetailHTML:  "<p>Claude Phone 1 详细介绍内容...</p>",
			Status:      1,
		},
		{
			ID:          2,
			CategoryID:  2,
			Name:        "Anthropic Book Pro",
			Subtitle:    "极致性能，为灵感创作而生",
			Description: "搭载专为大模型应用优化的新一代芯片，Anthropic Book Pro 拥有超凡的运算能力与极长续航。",
			MainImage:   "https://images.unsplash.com/photo-1517694712202-14dd9538aa97?auto=format&fit=crop&w=800&q=80",
			Images:      `["https://images.unsplash.com/photo-1517694712202-14dd9538aa97"]`,
			DetailHTML:  "<p>Anthropic Book Pro 详细介绍内容...</p>",
			Status:      1,
		},
		{
			ID:          3,
			CategoryID:  3,
			Name:        "Artifacts Earbuds",
			Subtitle:    "纯净原音，静享心流时刻",
			Description: "智能主动降噪耳机 Artifacts Earbuds，拥有高达 45dB 的宽频深度降噪，配合专研声学单元，为您还原音乐细节。",
			MainImage:   "https://images.unsplash.com/photo-1505740420928-5e560c06d30e?auto=format&fit=crop&w=800&q=80",
			Images:      `["https://images.unsplash.com/photo-1505740420928-5e560c06d30e"]`,
			DetailHTML:  "<p>Artifacts Earbuds 详细介绍内容...</p>",
			Status:      1,
		},
		{
			ID:          4,
			CategoryID:  4,
			Name:        "Spike Pad Air",
			Subtitle:    "轻薄随行，创意触手可及",
			Description: "Spike Pad Air 只有 6.1 毫米的厚度，极佳的手写笔体验与灵敏的触控反馈，不管是画草图、记笔记还是浏览网页都能轻松胜任。",
			MainImage:   "https://images.unsplash.com/photo-1544244015-0df4b3ffc6b0?auto=format&fit=crop&w=800&q=80",
			Images:      `["https://images.unsplash.com/photo-1544244015-0df4b3ffc6b0"]`,
			DetailHTML:  "<p>Spike Pad Air 详细介绍内容...</p>",
			Status:      1,
		},
	}
	for _, spu := range spus {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&spu).Error; err != nil {
			return err
		}
	}

	for _, sku := range seedSkus() {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&sku).Error; err != nil {
			return err
		}
	}
	return nil
}

func SeedInventoryData(db *gorm.DB) error {
	for _, sku := range seedSkus() {
		inventory := SkuInventory{SkuID: sku.ID, Available: sku.Stock}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&inventory).Error; err != nil {
			return err
		}
	}
	return nil
}

func SeedPromotionData(db *gorm.DB, userID uint) error {
	if userID == 0 {
		userID = 1
	}

	now := time.Now()
	coupons := []Coupon{
		{ID: 1, Name: "10元无门槛券", Type: 3, Value: 1000, MinAmount: 0, TotalStock: 100, RemainStock: 100, PerUserLimit: 1, StartTime: now, EndTime: now.AddDate(0, 1, 0)},
		{ID: 2, Name: "满500减50优惠券", Type: 1, Value: 5000, MinAmount: 50000, TotalStock: 100, RemainStock: 100, PerUserLimit: 1, StartTime: now, EndTime: now.AddDate(0, 1, 0)},
		{ID: 3, Name: "满1000打9折优惠券", Type: 2, Value: 90, MinAmount: 100000, TotalStock: 100, RemainStock: 100, PerUserLimit: 1, StartTime: now, EndTime: now.AddDate(0, 1, 0)},
		{ID: 4, Name: "满150减15券", Type: 1, Value: 1500, MinAmount: 15000, TotalStock: 100, RemainStock: 100, PerUserLimit: 1, StartTime: now, EndTime: now.AddDate(0, 1, 0)},
	}
	for _, coupon := range coupons {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&coupon).Error; err != nil {
			return err
		}
	}

	userCoupons := []UserCoupon{
		{UserID: userID, CouponID: 1, Status: UserCouponStatusAvailable},
		{UserID: userID, CouponID: 2, Status: UserCouponStatusAvailable},
		{UserID: userID, CouponID: 3, Status: UserCouponStatusAvailable},
	}
	for _, userCoupon := range userCoupons {
		if err := db.Where("user_id = ? AND coupon_id = ?", userCoupon.UserID, userCoupon.CouponID).
			FirstOrCreate(&userCoupon).Error; err != nil {
			return err
		}
	}
	return nil
}

func SeedAddressData(db *gorm.DB, userID uint) error {
	if userID == 0 {
		userID = 1
	}

	var count int64
	if err := db.Model(&Address{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	addresses := []Address{
		{
			UserID:        userID,
			ReceiverName:  "张小华",
			ReceiverPhone: "13800138000",
			Province:      "北京市",
			City:          "北京市",
			District:      "朝阳区",
			DetailAddress: "科创大厦 10 层 1001 室",
			IsDefault:     true,
		},
		{
			UserID:        userID,
			ReceiverName:  "李大明",
			ReceiverPhone: "13911112222",
			Province:      "上海市",
			City:          "上海市",
			District:      "浦东新区",
			DetailAddress: "世纪大道 88 号金茂大厦",
			IsDefault:     false,
		},
	}
	for _, address := range addresses {
		if err := db.Create(&address).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedSkus() []Sku {
	return []Sku{
		{ID: 1, SpuID: 1, Title: "Haiku (128GB)", Specs: `{"规格": "128GB / 温暖沙丘"}`, Price: 39900, Stock: 87},
		{ID: 2, SpuID: 1, Title: "Sonnet (256GB)", Specs: `{"规格": "256GB / 珊瑚礁"}`, Price: 59900, Stock: 50},
		{ID: 3, SpuID: 1, Title: "Opus (512GB)", Specs: `{"规格": "512GB / 深邃星空"}`, Price: 89900, Stock: 20},
		{ID: 4, SpuID: 2, Title: "Haiku Core (16G+512G)", Specs: `{"规格": "16GB / 512GB SSD / 银色"}`, Price: 899900, Stock: 15},
		{ID: 5, SpuID: 2, Title: "Sonnet Core (32G+1T)", Specs: `{"规格": "32GB / 1TB SSD / 深空灰"}`, Price: 1299900, Stock: 10},
		{ID: 6, SpuID: 2, Title: "Opus Core (64G+2T)", Specs: `{"规格": "64GB / 2TB SSD / 珊瑚金"}`, Price: 1899900, Stock: 5},
		{ID: 7, SpuID: 3, Title: "Standard Edition", Specs: `{"规格": "标准版 / 象牙白"}`, Price: 99900, Stock: 100},
		{ID: 8, SpuID: 3, Title: "ANC Pro Edition", Specs: `{"规格": "降噪旗舰版 / 珊瑚红"}`, Price: 149900, Stock: 45},
		{ID: 9, SpuID: 4, Title: "WiFi (128GB)", Specs: `{"规格": "128GB / 经典灰"}`, Price: 459900, Stock: 30},
		{ID: 10, SpuID: 4, Title: "Cellular + WiFi (256GB)", Specs: `{"规格": "256GB / 蜂窝版 / 沙丘金"}`, Price: 559900, Stock: 12},
	}
}

func SeedRBACData(db *gorm.DB) error {
	permissions := []Permission{
		{ID: 1, Code: "products:write", Name: "商品管理写入", Description: "创建、编辑商品及规格，切换上下架状态"},
		{ID: 2, Code: "orders:write", Name: "订单管理写入", Description: "订单发货"},
		{ID: 3, Code: "reviews:moderate", Name: "评价管理", Description: "审核与删除商品评价"},
		{ID: 4, Code: "finance:read", Name: "财务对账读取", Description: "查看资金对账流水"},
		{ID: 5, Code: "users:read", Name: "用户管理读取", Description: "查看用户列表"},
	}
	for _, p := range permissions {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&p).Error; err != nil {
			return err
		}
	}

	roles := []Role{
		{ID: 1, Name: "admin", Description: "系统管理员，拥有所有权限"},
		{ID: 2, Name: "operator", Description: "业务运营人员"},
		{ID: 3, Name: "user", Description: "普通商城注册用户"},
	}
	for _, r := range roles {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&r).Error; err != nil {
			return err
		}
	}

	rolePermissions := []RolePermission{
		{RoleID: 1, PermissionID: 1},
		{RoleID: 1, PermissionID: 2},
		{RoleID: 1, PermissionID: 3},
		{RoleID: 1, PermissionID: 4},
		{RoleID: 1, PermissionID: 5},

		{RoleID: 2, PermissionID: 1},
		{RoleID: 2, PermissionID: 2},
		{RoleID: 2, PermissionID: 3},
	}
	for _, rp := range rolePermissions {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&rp).Error; err != nil {
			return err
		}
	}
	return nil
}
