// Package model 定义 GORM 实体。
//
// 实体字段与数据库 schema（见 backend/migrations/）一一对应。
// GORM tag 同时声明字段映射与索引，便于通过结构差异排查 schema 漂移；
// 本项目生产环境使用 golang-migrate 手动迁移，不依赖 AutoMigrate。
package model

import "time"

// Post 表示博客文章实体，对应 posts 表。
//
// 字段含义参见 spec 数据模型章节；ContentMarkdown 为原文，
// ContentHTML 为入库时预渲染的 HTML，读取时零 CPU 开销。
type Post struct {
	ID              uint64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Slug            string     `gorm:"column:slug;size:200;not null;uniqueIndex:uniq_posts_slug" json:"slug"`
	Title           string     `gorm:"column:title;size:200;not null" json:"title"`
	Summary         string     `gorm:"column:summary;size:500" json:"summary"`
	ContentMarkdown string     `gorm:"column:content_markdown;type:mediumtext;not null" json:"content_markdown"`
	ContentHTML     string     `gorm:"column:content_html;type:mediumtext;not null" json:"content_html"`
	Status          string     `gorm:"column:status;size:20;not null;default:draft;index:idx_posts_status_published_at,priority:1;index:idx_posts_status_updated_at,priority:1" json:"status"`
	PublishedAt     *time.Time `gorm:"column:published_at;index:idx_posts_status_published_at,priority:2,sort:desc" json:"published_at"`
	CreatedAt       time.Time  `gorm:"column:created_at;not null" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at;not null;index:idx_posts_status_updated_at,priority:2,sort:desc" json:"updated_at"`
	ReadTime        int        `gorm:"column:read_time;not null;default:0" json:"read_time"`
	Toc             *string    `gorm:"column:toc;type:text" json:"toc"`
}

// TableName 指定 GORM 使用的表名。
func (Post) TableName() string {
	return "posts"
}
