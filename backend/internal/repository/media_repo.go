package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// MediaListParams 封装媒体列表查询参数。
//
// 用 struct 而非直接展开参数，避免 5 个参数（Query/MimeTypePrefix/Sort/Offset/Limit）
// 在调用方写错顺序。
type MediaListParams struct {
	Query          string // original_name 模糊搜索关键字，空则不过滤
	MimeTypePrefix string // mime_type 前缀筛选（如 "image/"），空则不过滤
	Sort           string // latest / name / size，空按 latest
	Offset         int
	Limit          int
}

// MediaRepository 定义媒体文件数据访问接口。
//
// 错误处理约定（与 PostRepository 一致）：
//   - GetByID 查询不到时返回 (nil, nil)，由 service 层判断 nil 返回 Not Found；
//   - 其他方法返回原始错误，由 service 层包装为业务错误。
type MediaRepository interface {
	Create(ctx context.Context, media *model.Media) error
	GetByID(ctx context.Context, id uint64) (*model.Media, error)
	List(ctx context.Context, params MediaListParams) ([]model.Media, int64, error)
	Delete(ctx context.Context, id uint64) error
}

type mediaRepository struct {
	db *gorm.DB
}

// NewMediaRepository 构造一个基于 *gorm.DB 的 MediaRepository 实现。
func NewMediaRepository(db *gorm.DB) MediaRepository {
	return &mediaRepository{db: db}
}

func (r *mediaRepository) Create(ctx context.Context, media *model.Media) error {
	return r.db.WithContext(ctx).Create(media).Error
}

func (r *mediaRepository) GetByID(ctx context.Context, id uint64) (*model.Media, error) {
	var m model.Media
	err := r.db.WithContext(ctx).First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// List 返回媒体列表与总数。
//   - Query 非空时按 original_name 模糊搜索
//   - MimeTypePrefix 非空时按 mime_type 前缀筛选（type=image → "image/"）
//   - Sort 支持 latest（默认，uploaded_at DESC）/ name（original_name ASC）/ size（size DESC）
func (r *mediaRepository) List(ctx context.Context, params MediaListParams) ([]model.Media, int64, error) {
	var media []model.Media
	var total int64
	q := r.db.WithContext(ctx).Model(&model.Media{})
	if params.Query != "" {
		q = q.Where("original_name LIKE ?", "%"+params.Query+"%")
	}
	if params.MimeTypePrefix != "" {
		q = q.Where("mime_type LIKE ?", params.MimeTypePrefix+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	order := "uploaded_at DESC"
	switch params.Sort {
	case "name":
		order = "original_name ASC"
	case "size":
		order = "size DESC"
	}
	if err := q.Order(order).Offset(params.Offset).Limit(params.Limit).Find(&media).Error; err != nil {
		return nil, 0, err
	}
	return media, total, nil
}

func (r *mediaRepository) Delete(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Delete(&model.Media{}, id).Error
}
