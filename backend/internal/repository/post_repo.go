package repository

import (
	"context"
	"errors"
	"time"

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
	// ListPublishedByTagSlug 返回指定 tag slug 下已发布文章（分页），按 published_at 倒序。
	// 用于 GET /api/posts?tag=xxx 与 GET /api/tags/:slug/posts。
	// tag 不存在时返回 (空切片, 0, nil)。
	ListPublishedByTagSlug(ctx context.Context, offset, limit int, tagSlug string) ([]model.Post, int64, error)
	// ListAllWithFilters 返回全部文章（含草稿），支持 status/q/tag 组合筛选，按 updated_at 倒序。
	// 用于管理端 GET /api/admin/posts（带 q/tag/status 查询参数）。
	ListAllWithFilters(ctx context.Context, offset, limit int, status, q, tagSlug string) ([]model.Post, int64, error)
	ExistsBySlug(ctx context.Context, slug string, excludeID uint64) (bool, error)
	// SearchPublished 在已发布文章的 title + content_markdown 上做 LIKE 模糊匹配，
	// 按 published_at 倒序分页返回。用于 GET /api/search。
	SearchPublished(ctx context.Context, q string, offset, limit int) ([]model.Post, int64, error)
	// CountByStatus 统计指定 status 的文章数；status 为空时统计全部文章。
	// 用于仪表盘统计的存量计数（total/published/draft）。
	CountByStatus(ctx context.Context, status string) (int64, error)
	// CountCreatedBetweenByStatus 统计 created_at 在 [start, end) 区间内、
	// 且 status 匹配的文章数；status 为空时不按状态筛选。
	// 用于仪表盘统计的本月/上月新增（含按状态细分）。
	CountCreatedBetweenByStatus(ctx context.Context, start, end time.Time, status string) (int64, error)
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

// ListPublishedByTagSlug 返回指定 tag slug 下已发布文章（分页），按 published_at 倒序。
//
// 通过 post_tags 关联表 JOIN tags（按 slug）+ posts（按 status=published）。
// tag slug 不存在时 JOIN 结果为空，返回 (空切片, 0, nil)。
func (r *postRepository) ListPublishedByTagSlug(ctx context.Context, offset, limit int, tagSlug string) ([]model.Post, int64, error) {
	var posts []model.Post
	var total int64
	q := r.db.WithContext(ctx).
		Model(&model.Post{}).
		Joins("JOIN post_tags ON post_tags.post_id = posts.id").
		Joins("JOIN tags ON tags.id = post_tags.tag_id").
		Where("posts.status = ?", "published").
		Where("tags.slug = ?", tagSlug)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("posts.published_at DESC").Offset(offset).Limit(limit).Find(&posts).Error; err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

// ListAllWithFilters 返回全部文章（含草稿），支持 status/q/tag 组合筛选，按 updated_at 倒序。
//
// 三个筛选参数均为可选（空字符串表示不筛选）：
//   - status：按 status 精确匹配；
//   - q：在 title 与 summary 上做 LIKE 模糊匹配；
//   - tagSlug：通过 post_tags JOIN tags 按 slug 筛选。
func (r *postRepository) ListAllWithFilters(ctx context.Context, offset, limit int, status, q, tagSlug string) ([]model.Post, int64, error) {
	var posts []model.Post
	var total int64
	query := r.db.WithContext(ctx).Model(&model.Post{})
	if status != "" {
		query = query.Where("posts.status = ?", status)
	}
	if q != "" {
		like := "%" + q + "%"
		query = query.Where("posts.title LIKE ? OR posts.summary LIKE ?", like, like)
	}
	if tagSlug != "" {
		query = query.
			Joins("JOIN post_tags ON post_tags.post_id = posts.id").
			Joins("JOIN tags ON tags.id = post_tags.tag_id").
			Where("tags.slug = ?", tagSlug)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("posts.updated_at DESC").Offset(offset).Limit(limit).Find(&posts).Error; err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

// SearchPublished 在已发布文章的 title + content_markdown 上做 LIKE 模糊匹配，
// 按 published_at 倒序分页返回。
//
// q 为空时由 service 层拦截返回 INVALID_REQUEST，本方法不重复校验。
// LIKE 参数 "%q%" 不做 SQL 转义（依赖 GORM 参数化查询防注入），但需注意 % 与 _ 通配符
// 会被当作 SQL 通配符匹配——博客搜索场景可接受（用户输入含 % 时匹配范围更广，不致错乱）。
func (r *postRepository) SearchPublished(ctx context.Context, q string, offset, limit int) ([]model.Post, int64, error) {
	var posts []model.Post
	var total int64
	like := "%" + q + "%"
	query := r.db.WithContext(ctx).
		Model(&model.Post{}).
		Where("status = ?", "published").
		Where("title LIKE ? OR content_markdown LIKE ?", like, like)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("published_at DESC").Offset(offset).Limit(limit).Find(&posts).Error; err != nil {
		return nil, 0, err
	}
	return posts, total, nil
}

// CountByStatus 统计指定 status 的文章数；status 为空时统计全部文章。
func (r *postRepository) CountByStatus(ctx context.Context, status string) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&model.Post{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// CountCreatedBetweenByStatus 统计 created_at 在 [start, end) 区间内、
// 且 status 匹配的文章数；status 为空时不按状态筛选。
func (r *postRepository) CountCreatedBetweenByStatus(ctx context.Context, start, end time.Time, status string) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&model.Post{}).
		Where("created_at >= ? AND created_at < ?", start, end)
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}
