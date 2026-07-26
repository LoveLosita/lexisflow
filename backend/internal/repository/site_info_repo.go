package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// SiteInfoRepository 定义站点信息数据访问接口。
//
// 错误处理约定（与 PostRepository 一致）：
//   - GetSingleton 查询不到时返回 (nil, nil)，由 service 层判断 nil 返回错误。
type SiteInfoRepository interface {
	GetSingleton(ctx context.Context) (*model.SiteInfo, error)
	Update(ctx context.Context, siteInfo *model.SiteInfo) error
}

type siteInfoRepository struct {
	db *gorm.DB
}

// NewSiteInfoRepository 构造一个基于 *gorm.DB 的 SiteInfoRepository 实现。
func NewSiteInfoRepository(db *gorm.DB) SiteInfoRepository {
	return &siteInfoRepository{db: db}
}

// GetSingleton 返回 id=1 的单行站点信息。
func (r *siteInfoRepository) GetSingleton(ctx context.Context) (*model.SiteInfo, error) {
	var s model.SiteInfo
	err := r.db.WithContext(ctx).First(&s, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Update 保存站点信息（全字段更新，与 PostRepository.Update 用 Save 一致）。
func (r *siteInfoRepository) Update(ctx context.Context, siteInfo *model.SiteInfo) error {
	return r.db.WithContext(ctx).Save(siteInfo).Error
}
