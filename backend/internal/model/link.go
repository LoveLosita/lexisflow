package model

import "time"

// Link 表示友链实体，对应 links 表。
//
// SortOrder 控制展示顺序（升序），同序按 CreatedAt 升序。
type Link struct {
	ID          uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"column:name;size:100;not null" json:"name"`
	URL         string    `gorm:"column:url;size:500;not null" json:"url"`
	Description *string   `gorm:"column:description;size:200" json:"description"`
	SortOrder   int       `gorm:"column:sort_order;not null;default:0;index:idx_links_sort_order" json:"sort_order"`
	CreatedAt   time.Time `gorm:"column:created_at;not null" json:"created_at"`
}

// TableName 指定 GORM 使用的表名。
func (Link) TableName() string {
	return "links"
}
