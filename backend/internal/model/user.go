package model

import "time"

// User 表示管理员账户实体，对应 users 表。
//
// 本阶段仅支持单管理员（见 spec D2），PasswordHash 为 bcrypt 哈希，
// JSON 序列化时通过 `json:"-"` 标签排除，避免哈希值泄露到响应体。
type User struct {
	ID           uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Username     string    `gorm:"column:username;size:50;not null;uniqueIndex:uniq_users_username" json:"username"`
	PasswordHash string    `gorm:"column:password_hash;size:255;not null" json:"-"`
	CreatedAt    time.Time `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;not null" json:"updated_at"`
}

// TableName 指定 GORM 使用的表名。
func (User) TableName() string {
	return "users"
}
