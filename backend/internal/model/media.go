package model

import "time"

// Media 表示媒体文件实体，对应 media 表。
//
// Filename 为存储文件名（UUID + 扩展名），OriginalName 为用户上传的原文件名；
// Width / Height 仅图片类型填充，非图片类型为 nil。
type Media struct {
	ID           uint64    `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Filename     string    `gorm:"column:filename;size:255;not null" json:"filename"`
	OriginalName string    `gorm:"column:original_name;size:255;not null;index:idx_media_original_name" json:"original_name"`
	MimeType     string    `gorm:"column:mime_type;size:100;not null" json:"mime_type"`
	Size         int64     `gorm:"column:size;not null" json:"size"`
	URL          string    `gorm:"column:url;size:500;not null" json:"url"`
	Width        *int      `gorm:"column:width" json:"width"`
	Height       *int      `gorm:"column:height" json:"height"`
	UploadedAt   time.Time `gorm:"column:uploaded_at;not null;index:idx_media_uploaded_at_desc,sort:desc" json:"uploaded_at"`
}

// TableName 指定 GORM 使用的表名。
func (Media) TableName() string {
	return "media"
}
