package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// PostRepository 定义文章数据访问接口。
//
// 错误处理约定：
//   - GetByID / GetBySlug 查询不到时返回 (nil, nil)，由 service 层判断 nil 返回 Not Found；
//   - 其他方法返回原始错误，由 service 层包装为业务错误。
type PostRepository interface {
	Create(ctx context.Context, post *model.Post) error
	Update(ctx context.Context, post *model.Post) error
	Delete(ctx context.Context, id uint64) error
	GetByID(ctx context.Context, id uint64) (*model.Post, error)
	GetBySlug(ctx context.Context, slug string) (*model.Post, error)
	ListPublished(ctx context.Context, offset, limit int) ([]model.Post, int64, error)
	ListAll(ctx context.Context, offset, limit int, status string) ([]model.Post, int64, error)
	ExistsBySlug(ctx context.Context, slug string, excludeID uint64) (bool, error)
}

type postRepository struct {
	db *gorm.DB
}

// NewPostRepository 构造一个基于 *gorm.DB 的 PostRepository 实现。
func NewPostRepository(db *gorm.DB) PostRepository {
	return &postRepository{db: db}
}

func (r *postRepository) Create(ctx context.Context, post *model.Post) error {
	return r.db.WithContext(ctx).Create(post).Error
}

func (r *postRepository) Update(ctx context.Context, post *model.Post) error {
	return r.db.WithContext(ctx).Save(post).Error
}

func (r *postRepository) Delete(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Delete(&model.Post{}, id).Error
}

func (r *postRepository) GetByID(ctx context.Context, id uint64) (*model.Post, error) {
	var p model.Post
	err := r.db.WithContext(ctx).First(&p, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *postRepository) GetBySlug(ctx context.Context, slug string) (*model.Post, error) {
	var p model.Post
	err := r.db.WithContext(ctx).Where("slug = ?", slug).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListPublished 返回已发布文章列表，按 published_at 倒序。
// 同时返回总数用于分页响应。
func (r *postRepository) ListPublished(ctx context.Context, offset, limit int) ([]model.Post, int64, error) {
	var posts []model.Post
	var total int64
	q := r.db.WithContext(ctx).Model(&model.Post{}).Where("status = ?", "published")
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("published_at DESC").Offset(offset).Limit(limit).Find(&posts).Error; err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

// ListAll 返回全部文章（含草稿），按 updated_at 倒序。
// status 为空时不过滤，非空时按 status 过滤。
func (r *postRepository) ListAll(ctx context.Context, offset, limit int, status string) ([]model.Post, int64, error) {
	var posts []model.Post
	var total int64
	q := r.db.WithContext(ctx).Model(&model.Post{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("updated_at DESC").Offset(offset).Limit(limit).Find(&posts).Error; err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

// ExistsBySlug 检查指定 slug 是否已存在。
// excludeID 用于更新场景排除自身记录，为 0 时不排除（创建场景）。
func (r *postRepository) ExistsBySlug(ctx context.Context, slug string, excludeID uint64) (bool, error) {
	var count int64
	q := r.db.WithContext(ctx).Model(&model.Post{}).Where("slug = ?", slug)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
