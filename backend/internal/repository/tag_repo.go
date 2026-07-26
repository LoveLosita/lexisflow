package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// TagWithCount 表示标签云所需的数据：标签名、slug、该标签下已发布文章数。
//
// 作为 Repository 层 DTO 直接对应 spec 中 GET /api/tags 的响应字段，
// service 层可直接序列化返回，避免再定义一层重复结构。
type TagWithCount struct {
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Count int64  `json:"count"`
}

// TagRepository 定义标签数据访问接口。
//
// 错误处理约定（与 PostRepository 一致）：
//   - GetBySlug 查询不到时返回 (nil, nil)，由 service 层判断 nil 返回 Not Found；
//   - 其他方法返回原始错误，由 service 层包装为业务错误。
type TagRepository interface {
	Create(ctx context.Context, tag *model.Tag) error
	GetBySlug(ctx context.Context, slug string) (*model.Tag, error)
	ListAll(ctx context.Context) ([]model.Tag, error)
	ListWithCount(ctx context.Context) ([]TagWithCount, error)
	SyncPostTags(ctx context.Context, postID uint64, tagIDs []uint64) error
	ListByPostID(ctx context.Context, postID uint64) ([]model.Tag, error)
	CountPostsByTag(ctx context.Context, tagID uint64) (int64, error)
	FindOrCreateByNames(ctx context.Context, tags []model.Tag) ([]model.Tag, error)
}

type tagRepository struct {
	db *gorm.DB
}

// NewTagRepository 构造一个基于 *gorm.DB 的 TagRepository 实现。
func NewTagRepository(db *gorm.DB) TagRepository {
	return &tagRepository{db: db}
}

func (r *tagRepository) Create(ctx context.Context, tag *model.Tag) error {
	return r.db.WithContext(ctx).Create(tag).Error
}

func (r *tagRepository) GetBySlug(ctx context.Context, slug string) (*model.Tag, error) {
	var t model.Tag
	err := r.db.WithContext(ctx).Where("slug = ?", slug).First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListAll 返回所有标签，按 id 升序。管理端编辑器自动补全用，不分页。
func (r *tagRepository) ListAll(ctx context.Context) ([]model.Tag, error) {
	var tags []model.Tag
	err := r.db.WithContext(ctx).Order("id ASC").Find(&tags).Error
	return tags, err
}

// ListWithCount 返回标签云数据：标签名、slug、该标签下已发布文章数。
// 仅返回有已发布文章的标签，按 count 降序、name 升序排列。
func (r *tagRepository) ListWithCount(ctx context.Context) ([]TagWithCount, error) {
	var result []TagWithCount
	err := r.db.WithContext(ctx).
		Model(&model.Tag{}).
		Select("tags.name, tags.slug, COUNT(post_tags.post_id) AS count").
		Joins("JOIN post_tags ON post_tags.tag_id = tags.id").
		Joins("JOIN posts ON posts.id = post_tags.post_id").
		Where("posts.status = ?", "published").
		Group("tags.id").
		Order("count DESC, tags.name ASC").
		Scan(&result).Error
	return result, err
}

// SyncPostTags 在事务内同步文章-标签关联：先删除旧关联，再插入新关联。
// tagIDs 为空时等同于解除所有关联。
func (r *tagRepository) SyncPostTags(ctx context.Context, postID uint64, tagIDs []uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("post_id = ?", postID).Delete(&model.PostTag{}).Error; err != nil {
			return err
		}
		if len(tagIDs) == 0 {
			return nil
		}
		now := time.Now()
		postTags := make([]model.PostTag, 0, len(tagIDs))
		for _, tagID := range tagIDs {
			postTags = append(postTags, model.PostTag{
				PostID:    postID,
				TagID:     tagID,
				CreatedAt: now,
			})
		}
		return tx.Create(&postTags).Error
	})
}

// ListByPostID 返回指定文章关联的所有标签，按 tag id 升序。
func (r *tagRepository) ListByPostID(ctx context.Context, postID uint64) ([]model.Tag, error) {
	var tags []model.Tag
	err := r.db.WithContext(ctx).
		Model(&model.Tag{}).
		Joins("JOIN post_tags ON post_tags.tag_id = tags.id").
		Where("post_tags.post_id = ?", postID).
		Order("tags.id ASC").
		Find(&tags).Error
	return tags, err
}

// CountPostsByTag 统计指定标签下的已发布文章数。
func (r *tagRepository) CountPostsByTag(ctx context.Context, tagID uint64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.PostTag{}).
		Joins("JOIN posts ON posts.id = post_tags.post_id").
		Where("post_tags.tag_id = ? AND posts.status = ?", tagID, "published").
		Count(&count).Error
	return count, err
}

// FindOrCreateByNames 批量查找或创建标签。
//
// 入参 tags 已由 service 层填充 Name 与 Slug；本方法按 Name 在库中查找：
//   - 已存在：直接复用（含 ID），忽略入参的 Slug（以库中现存为准，避免 slug 漂移）
//   - 不存在：用入参的 Name + Slug 创建新记录
//
// 返回值按入参 tags 的顺序排列，每项均含 ID。
func (r *tagRepository) FindOrCreateByNames(ctx context.Context, tags []model.Tag) ([]model.Tag, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	var existing []model.Tag
	if err := r.db.WithContext(ctx).Where("name IN ?", names).Find(&existing).Error; err != nil {
		return nil, err
	}
	byName := make(map[string]model.Tag, len(tags))
	for _, t := range existing {
		byName[t.Name] = t
	}
	var toCreate []model.Tag
	for _, t := range tags {
		if _, ok := byName[t.Name]; !ok {
			toCreate = append(toCreate, t)
		}
	}
	if len(toCreate) > 0 {
		if err := r.db.WithContext(ctx).Create(&toCreate).Error; err != nil {
			return nil, err
		}
		for _, t := range toCreate {
			byName[t.Name] = t
		}
	}
	result := make([]model.Tag, 0, len(tags))
	for _, t := range tags {
		result = append(result, byName[t.Name])
	}
	return result, nil
}
