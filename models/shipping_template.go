package models

import "time"

// ShippingTemplate 运费模板
type ShippingTemplate struct {
	ID            uint                     `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Name          string                   `gorm:"column:name;type:varchar(64);not null" json:"name"`
	FreeThreshold int                      `gorm:"column:free_threshold;default:0;not null" json:"freeThreshold"` // 免邮金额门槛（分），0表示不免邮
	BaseWeightG   int                      `gorm:"column:base_weight_g;default:1000;not null" json:"baseWeightG"` // 首重克数
	BasePrice     int                      `gorm:"column:base_price;default:0;not null" json:"basePrice"`         // 首重价格（分）
	ExtraWeightG  int                      `gorm:"column:extra_weight_g;default:1000;not null" json:"extraWeightG"` // 续重克数
	ExtraPrice    int                      `gorm:"column:extra_price;default:0;not null" json:"extraPrice"`       // 续重价格（分）
	CreatedAt     time.Time                `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"createdAt"`
	UpdatedAt     time.Time                `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updatedAt"`
	Regions       []ShippingTemplateRegion `gorm:"foreignKey:TemplateID" json:"regions,omitempty"`
}

// ShippingTemplateRegion 运费模板特殊区域加价配置
type ShippingTemplateRegion struct {
	ID         uint      `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	TemplateID uint      `gorm:"column:template_id;not null;index" json:"templateId"`
	Province   string    `gorm:"column:province;type:varchar(64);not null" json:"province"`
	ExtraFee   int       `gorm:"column:extra_fee;default:0;not null" json:"extraFee"` // 附加费（分）
	CreatedAt  time.Time `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"createdAt"`
	UpdatedAt  time.Time `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updatedAt"`
}
