package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// LinkRepository 定义友链数据访问接口。
type LinkRepository interface {
	ListAll(ctx context.Context) ([]model.Link, error)
}

type linkRepository struct {
	db *gorm.DB
}

// NewLinkRepository 构造一个基于 *gorm.DB 的 LinkRepository 实现。
func NewLinkRepository(db *gorm.DB) LinkRepository {
	return &linkRepository{db: db}
}

// ListAll 返回所有友链，按 sort_order 升序，同序按 created_at 升序。
func (r *linkRepository) ListAll(ctx context.Context) ([]model.Link, error) {
	var links []model.Link
	err := r.db.WithContext(ctx).Order("sort_order ASC, created_at ASC").Find(&links).Error
	return links, err
}
