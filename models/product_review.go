package models

import "time"

type ProductReview struct {
	ID        uint      `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	UserID    uint      `gorm:"column:user_id;not null;index;uniqueIndex:uniq_product_review_user_order_sku" json:"userId"`
	Username  string    `gorm:"column:username;type:varchar(64);not null" json:"username"`
	SpuID     uint      `gorm:"column:spu_id;not null;index" json:"spuId"`
	SkuID     uint      `gorm:"column:sku_id;not null;index;uniqueIndex:uniq_product_review_user_order_sku" json:"skuId"`
	OrderID   string    `gorm:"column:order_id;type:varchar(64);not null;index;uniqueIndex:uniq_product_review_user_order_sku" json:"orderId"`
	Rating    int       `gorm:"column:rating;not null" json:"rating"` // 1-5 星
	Comment   string    `gorm:"column:comment;type:text" json:"comment"`
	Images    string    `gorm:"column:images;type:jsonb;default:'[]'" json:"images"` // 图片 JSON 数组
	Status    int       `gorm:"column:status;default:1;not null" json:"status"`      // 1: 显示, 2: 隐藏/审核中
	CreatedAt time.Time `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"createdAt"`
}

func (ProductReview) TableName() string {
	return "product_reviews"
}
