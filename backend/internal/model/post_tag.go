package model

import "time"

// PostTag 表示文章-标签的多对多关联，对应 post_tags 表。
//
// 复合主键 (PostID, TagID)；双外键在迁移文件中声明 ON DELETE CASCADE。
type PostTag struct {
	PostID    uint64    `gorm:"column:post_id;primaryKey" json:"post_id"`
	TagID     uint64    `gorm:"column:tag_id;primaryKey" json:"tag_id"`
	CreatedAt time.Time `gorm:"column:created_at;not null" json:"created_at"`
}

// TableName 指定 GORM 使用的表名。
func (PostTag) TableName() string {
	return "post_tags"
}
