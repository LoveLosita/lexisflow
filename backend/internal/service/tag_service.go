package service

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// TagCloudItem 是标签云的单个条目，对应 spec GET /api/tags 响应项。
type TagCloudItem struct {
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Count int64  `json:"count"`
	Size  string `json:"size"` // xs/sm/md/lg/xl
}

// TagDetail 是标签详情，对应 spec GET /api/tags/:slug 响应。
type TagDetail struct {
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Count       int64   `json:"count"`
	Description *string `json:"description"`
}

// TagService 定义标签业务逻辑接口。
//
// 依赖 repository.TagRepository、repository.PostRepository、Cache、*cacheLoader 四个抽象，
// 具体实现由 fx 装配阶段注入。
type TagService interface {
	ListCloud(ctx context.Context) ([]TagCloudItem, error)
	GetBySlug(ctx context.Context, slug string) (*TagDetail, error)
	ListPostsByTagSlug(ctx context.Context, slug string, page, pageSize int) (*PaginatedResponse[PostListItem], error)
	SyncPostTags(ctx context.Context, postID uint64, tagNames []string) ([]model.Tag, error)
	ListAllForAdmin(ctx context.Context) ([]model.Tag, error)
}

type tagService struct {
	tagRepo  repository.TagRepository
	postRepo repository.PostRepository
	cache    Cache        // 写时失效（Del / DeleteByPattern）
	loader   *cacheLoader // 读时 cache-aside + singleflight
}

// NewTagService 构造一个 TagService 实现。
//
// cache 用于写时失效（直接 Del key），loader 用于读时 GetOrLoad 合并回源。
// 两者底层指向同一 Redis，分两处注入是因为读路径走 singleflight 合并、写路径直接删 key，
// 职责不同（沿用现有 PostService 持有 cache 字段的模式，叠加 loader 用于新缓存策略）。
func NewTagService(tagRepo repository.TagRepository, postRepo repository.PostRepository, cache Cache, loader *cacheLoader) TagService {
	return &tagService{tagRepo: tagRepo, postRepo: postRepo, cache: cache, loader: loader}
}

// ListCloud 返回标签云（走缓存）。
//
// 缓存 key 为 tagsCloudKey()，load 闭包查 ListWithCount 并按 count 计算 size 后序列化。
// size 分级规则（spec C1）：0-2=xs, 3-5=sm, 6-10=md, 11-20=lg, 21+=xl。
func (s *tagService) ListCloud(ctx context.Context) ([]TagCloudItem, error) {
	raw, err := s.loader.GetOrLoad(ctx, tagsCloudKey(), 0, func(ctx context.Context) (string, error) {
		items, err := s.tagRepo.ListWithCount(ctx)
		if err != nil {
			return "", err
		}
		cloud := make([]TagCloudItem, len(items))
		for i, it := range items {
			cloud[i] = TagCloudItem{
				Name:  it.Name,
				Slug:  it.Slug,
				Count: it.Count,
				Size:  tagCloudSize(it.Count),
			}
		}
		data, mErr := json.Marshal(cloud)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}
	var result []TagCloudItem
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	return result, nil
}

// GetBySlug 返回标签详情（走缓存）。
//
// 缓存 key 为 tagDetailKey(slug)。load 闭包查 tagRepo.GetBySlug，nil 时返回 ErrNotFound
// （load 失败不缓存，让 controller 返回 404），否则用 CountPostsByTag 取 count 构造 TagDetail。
func (s *tagService) GetBySlug(ctx context.Context, slug string) (*TagDetail, error) {
	raw, err := s.loader.GetOrLoad(ctx, tagDetailKey(slug), 0, func(ctx context.Context) (string, error) {
		tag, err := s.tagRepo.GetBySlug(ctx, slug)
		if err != nil {
			return "", err
		}
		if tag == nil {
			return "", ErrNotFound
		}
		count, err := s.tagRepo.CountPostsByTag(ctx, tag.ID)
		if err != nil {
			return "", err
		}
		detail := TagDetail{
			Name:        tag.Name,
			Slug:        tag.Slug,
			Count:       count,
			Description: tag.Description,
		}
		data, mErr := json.Marshal(detail)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}
	var result TagDetail
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ListPostsByTagSlug 返回标签下已发布文章列表（走缓存，分页）。
//
// 缓存 key 为 tagPostsKey(slug, page, pageSize)。load 闭包先验证标签存在
// （不存在返回 ErrNotFound），再调 postRepo.ListPublishedByTagSlug 取分页文章，
// 逐篇联表取 tags 构造 PostListItem。
//
// tags 联表采用 N+1 查询（每篇 ListByPostID）：标签详情页 pageSize 通常 ≤20，
// 且结果被缓存 7 天，N+1 仅在缓存未命中时发生，成本可接受
// （KISS，不为低频路径引入批量查询方法）。
func (s *tagService) ListPostsByTagSlug(ctx context.Context, slug string, page, pageSize int) (*PaginatedResponse[PostListItem], error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	raw, err := s.loader.GetOrLoad(ctx, tagPostsKey(slug, page, pageSize), 0, func(ctx context.Context) (string, error) {
		tag, err := s.tagRepo.GetBySlug(ctx, slug)
		if err != nil {
			return "", err
		}
		if tag == nil {
			return "", ErrNotFound
		}

		posts, total, err := s.postRepo.ListPublishedByTagSlug(ctx, offset, pageSize, slug)
		if err != nil {
			return "", err
		}

		items := make([]PostListItem, len(posts))
		for i, p := range posts {
			tags, tErr := s.tagRepo.ListByPostID(ctx, p.ID)
			if tErr != nil {
				return "", tErr
			}
			refs := make([]PostTagItem, len(tags))
			for j, t := range tags {
				refs[j] = PostTagItem{Name: t.Name, Slug: t.Slug}
			}
			items[i] = PostListItem{
				ID:          p.ID,
				Title:       p.Title,
				Slug:        p.Slug,
				Summary:     p.Summary,
				Status:      p.Status,
				PublishedAt: p.PublishedAt,
				ReadTime:    p.ReadTime,
				Tags:        refs,
			}
		}

		resp := PaginatedResponse[PostListItem]{
			Data:       items,
			Pagination: Pagination{Page: page, PageSize: pageSize, Total: total},
		}
		data, mErr := json.Marshal(resp)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}

	var result PaginatedResponse[PostListItem]
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// SyncPostTags 同步文章的标签关联，保留交集，无引用 tag 保留记录。
//
// 调用方：PostService.Create/Update。tagNames 为标签名称数组，service 层负责 slug 生成。
//
// 流程：
//  1. 为每个 name 生成 slug，构造 []model.Tag
//  2. FindOrCreateByNames 查找或创建（按 name 复用，已存在则忽略入参 slug）
//  3. SyncPostTags 同步关联（先删旧关联再插新关联，会触发 PostTag AfterDelete/AfterCreate 钩子）
//
// 缓存失效由 GORM PostTag 钩子自动触发（InvalidateOnTagChange），
// service 层无需手动调用 Del，业务逻辑与缓存解耦。
func (s *tagService) SyncPostTags(ctx context.Context, postID uint64, tagNames []string) ([]model.Tag, error) {
	inputTags := make([]model.Tag, len(tagNames))
	for i, name := range tagNames {
		inputTags[i] = model.Tag{Name: name, Slug: generateTagSlug(name)}
	}

	newTags, err := s.tagRepo.FindOrCreateByNames(ctx, inputTags)
	if err != nil {
		return nil, err
	}

	tagIDs := make([]uint64, len(newTags))
	for i, t := range newTags {
		tagIDs[i] = t.ID
	}
	if err := s.tagRepo.SyncPostTags(ctx, postID, tagIDs); err != nil {
		return nil, err
	}

	return newTags, nil
}

// ListAllForAdmin 返回所有标签（管理端编辑器自动补全用，不分页，不走缓存）。
func (s *tagService) ListAllForAdmin(ctx context.Context) ([]model.Tag, error) {
	return s.tagRepo.ListAll(ctx)
}

// tagCloudSize 按 count 返回标签云字号分级。
// 规则（spec C1）：0-2=xs, 3-5=sm, 6-10=md, 11-20=lg, 21+=xl。
func tagCloudSize(count int64) string {
	switch {
	case count <= 2:
		return "xs"
	case count <= 5:
		return "sm"
	case count <= 10:
		return "md"
	case count <= 20:
		return "lg"
	default:
		return "xl"
	}
}

// generateTagSlug 把标签名转为 URL 友好的 slug（spec C11 简化方案）。
//
// 英文标签：转 lowercase + 空格/标点转 -，如 "Distributed Systems" → "distributed-systems"。
// 中文标签：全非 ASCII 时用 md5 前 8 位 hex 兜底（spec C11 建议拼音首字母+hash，
// 但引入拼音库违反 KISS，这里用纯 hash 兜底；冲突时由 FindOrCreateByNames 复用同名 tag 避免）。
// nonAlphanumeric 正则复用 post_service.go 中的定义（[^a-z0-9]+）。
// 同时被 PostService.syncTags 与 TagService.SyncPostTags 调用。
func generateTagSlug(name string) string {
	s := strings.ToLower(name)
	s = nonAlphanumeric.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		h := md5.Sum([]byte(name))
		return hex.EncodeToString(h[:4])
	}
	return s
}
