package model

import "time"

// SiteInfo 表示站点信息实体，对应 site_info 表（单行表，id 固定为 1）。
//
// AuthorBio 与 AboutSections 字段在数据库中存为 TEXT（JSON 字符串），
// 由 service 层负责 JSON 序列化/反序列化（解为字符串数组或段落对象数组）。
type SiteInfo struct {
	ID            int8      `gorm:"column:id;primaryKey" json:"id"`
	AuthorName    string    `gorm:"column:author_name;size:50;not null" json:"author_name"`
	AuthorRole    *string   `gorm:"column:author_role;size:100" json:"author_role"`
	AuthorAvatar  *string   `gorm:"column:author_avatar;size:500" json:"author_avatar"`
	AuthorBio     *string   `gorm:"column:author_bio;type:text" json:"author_bio"`
	SocialGithub  *string   `gorm:"column:social_github;size:200" json:"social_github"`
	SocialTwitter *string   `gorm:"column:social_twitter;size:200" json:"social_twitter"`
	SocialEmail   *string   `gorm:"column:social_email;size:200" json:"social_email"`
	AboutSections *string   `gorm:"column:about_sections;type:text" json:"about_sections"`
	UpdatedAt     time.Time `gorm:"column:updated_at;not null" json:"updated_at"`
}

// TableName 指定 GORM 使用的表名。
func (SiteInfo) TableName() string {
	return "site_info"
}
