package models

import (
	"time"
)

const (
	UserRoleUser     = "user"
	UserRoleAdmin    = "admin"
	UserRoleOperator = "operator"
)

// User 用户模型
type User struct {
	ID           uint       `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Username     string     `gorm:"column:username;unique;type:varchar(64);not null" json:"username"`
	PasswordHash string     `gorm:"column:password_hash;type:varchar(256);not null" json:"-"`
	Email        string     `gorm:"column:email;type:varchar(128)" json:"email"`
	Role         string     `gorm:"column:role;type:varchar(32);default:'user';not null" json:"role"`
	Phone        string     `gorm:"column:phone;type:varchar(32)" json:"phone"`
	Nickname     string     `gorm:"column:nickname;type:varchar(64)" json:"nickname"`
	Avatar       string     `gorm:"column:avatar;type:varchar(512)" json:"avatar"`
	Gender       int        `gorm:"column:gender;default:0" json:"gender"` // 0: unknown, 1: male, 2: female
	Birthday     *time.Time `gorm:"column:birthday" json:"birthday,omitempty"`
	Status       int        `gorm:"column:status;default:1" json:"status"` // 1: normal, 2: frozen, 3: terminated
	CreatedAt    time.Time  `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"createdAt"`
	UpdatedAt    time.Time  `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updatedAt"`
}
