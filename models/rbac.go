package models

import "time"

type Role struct {
	ID          uint         `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Name        string       `gorm:"column:name;type:varchar(64);not null;unique" json:"name"` // e.g. "admin", "operator", "user"
	Description string       `gorm:"column:description;type:varchar(256)" json:"description"`
	CreatedAt   time.Time    `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"createdAt"`
	Permissions []Permission `gorm:"many2many:role_permissions;joinForeignKey:RoleID;joinReferences:PermissionID" json:"permissions"`
}

func (Role) TableName() string {
	return "roles"
}

type Permission struct {
	ID          uint      `gorm:"primaryKey;column:id;autoIncrement" json:"id"`
	Code        string    `gorm:"column:code;type:varchar(64);not null;unique" json:"code"` // e.g. "products:write", "orders:write"
	Name        string    `gorm:"column:name;type:varchar(64);not null" json:"name"`
	Description string    `gorm:"column:description;type:varchar(256)" json:"description"`
	CreatedAt   time.Time `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"createdAt"`
}

func (Permission) TableName() string {
	return "permissions"
}

type RolePermission struct {
	RoleID       uint `gorm:"primaryKey;column:role_id" json:"roleId"`
	PermissionID uint `gorm:"primaryKey;column:permission_id" json:"permissionId"`
}

func (RolePermission) TableName() string {
	return "role_permissions"
}
