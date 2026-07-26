package model

import "time"

// Tag 表示文章标签实体，对应 tags 表。
//
// Slug 为 URL 友好标识，全局唯一；Description 可空（tag-detail 页展示用）。
type Tag struct {
	ID          uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"column:name;size:50;not null" json:"name"`
	Slug        string    `gorm:"column:slug;size:50;not null;uniqueIndex:uniq_tags_slug" json:"slug"`
	Description *string   `gorm:"column:description;size:200" json:"description"`
	CreatedAt   time.Time `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;not null" json:"updated_at"`
}

// TableName 指定 GORM 使用的表名。
func (Tag) TableName() string {
	return "tags"
}
