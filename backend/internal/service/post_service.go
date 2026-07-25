package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// PostService 定义文章业务逻辑接口。
//
// 依赖倒置：本接口依赖 repository.PostRepository、MarkdownRenderer、Cache 三个抽象，
// 具体实现由 fx 装配阶段注入，service 包不感知具体类型。
type PostService interface {
	Create(ctx context.Context, input CreatePostInput) (*model.Post, error)
	Update(ctx context.Context, id uint64, input UpdatePostInput) (*model.Post, error)
	Delete(ctx context.Context, id uint64) error
	GetByID(ctx context.Context, id uint64) (*model.Post, error)
	GetPublishedBySlug(ctx context.Context, slug string) (*model.Post, error)
	ListPublished(ctx context.Context, offset, limit int) ([]model.Post, int64, error)
	ListAll(ctx context.Context, offset, limit int, status string) ([]model.Post, int64, error)
}

// CreatePostInput 是创建文章的输入。
type CreatePostInput struct {
	Title           string
	Summary         string
	ContentMarkdown string
	Slug            string // 可选，为空时自动从 title 生成
	Status          string // draft | published；为空时默认 draft
}

// UpdatePostInput 是更新文章的输入。
//
// 字段更新策略：
//   - Title / ContentMarkdown / Slug / Status：非空时才更新（避免误清空 NOT NULL 字段）；
//   - Summary：直接覆盖（允许置空，spec 中 summary 可为 NULL）。
//
// controller 层负责解析 JSON 并填充此结构；若需 PATCH 语义（区分"未传"与"传空"），
// 应在 controller 层用 *string 解析后转换为本结构。
type UpdatePostInput struct {
	Title           string
	Summary         string
	ContentMarkdown string
	Slug            string
	Status          string
}

type postService struct {
	repo     repository.PostRepository
	renderer MarkdownRenderer
	cache    Cache
}

// NewPostService 构造一个 PostService 实现。
//
// 写缓存时调用 Cache.Set(ctx, key, value, 0)，ttl=0 由 Cache 实现使用自身默认 TTL
// （redisCache 在 NewRedisCache 时传入 ttl），service 层不感知具体 TTL（依赖倒置）。
func NewPostService(repo repository.PostRepository, renderer MarkdownRenderer, cache Cache) PostService {
	return &postService{repo: repo, renderer: renderer, cache: cache}
}

// Create 创建文章。
//
// 流程：
//  1. 校验 title / content_markdown 非空，status 合法
//  2. 生成 slug：input.Slug 非空用指定值（冲突返回 ErrConflict），
//     为空则自动生成（冲突时追加 -xxxx 随机串重试，最多 3 次）
//  3. markdown 渲染为 HTML
//  4. status=published 时设置 published_at
//  5. 写 DB
//  6. 失效缓存（即便新 slug 通常不在缓存中，Del 不存在的 key 无副作用）
func (s *postService) Create(ctx context.Context, input CreatePostInput) (*model.Post, error) {
	if input.Title == "" {
		return nil, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}
	if input.ContentMarkdown == "" {
		return nil, fmt.Errorf("%w: content_markdown is required", ErrInvalidInput)
	}

	status := input.Status
	if status == "" {
		status = "draft"
	}
	if status != "draft" && status != "published" {
		return nil, fmt.Errorf("%w: invalid status %q", ErrInvalidInput, status)
	}

	slug, err := s.resolveSlug(ctx, input.Slug, input.Title)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	post := &model.Post{
		Slug:            slug,
		Title:           input.Title,
		Summary:         input.Summary,
		ContentMarkdown: input.ContentMarkdown,
		ContentHTML:     s.renderer.Render(input.ContentMarkdown),
		Status:          status,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if status == "published" {
		post.PublishedAt = &now
	}

	if err := s.repo.Create(ctx, post); err != nil {
		return nil, err
	}

	s.invalidateCache(ctx, post.Slug)
	return post, nil
}

// resolveSlug 解析最终 slug。
//
// 用户指定 slug（input.Slug 非空）：冲突直接返回 ErrConflict（spec scenario: slug 冲突 → 409）。
// 自动生成 slug：冲突时追加 -xxxx 随机串重试，最多 3 次仍冲突返回 ErrConflict。
func (s *postService) resolveSlug(ctx context.Context, specified, title string) (string, error) {
	if specified != "" {
		exists, err := s.repo.ExistsBySlug(ctx, specified, 0)
		if err != nil {
			return "", err
		}
		if exists {
			return "", fmt.Errorf("%w: slug %q already exists", ErrConflict, specified)
		}
		return specified, nil
	}

	slug := generateSlug(title)
	for attempts := 0; ; attempts++ {
		exists, err := s.repo.ExistsBySlug(ctx, slug, 0)
		if err != nil {
			return "", err
		}
		if !exists {
			return slug, nil
		}
		if attempts >= 3 {
			return "", fmt.Errorf("%w: slug %q still conflicts after retries", ErrConflict, slug)
		}
		slug = appendRandomSuffix(slug)
	}
}

// Update 更新文章。
//
// 流程：
//  1. 存在性检查（不存在返回 ErrNotFound）
//  2. 按 UpdatePostInput 字段策略更新
//  3. slug 变更时做冲突检查（排除自身 ID）
//  4. content_markdown 变更时重新渲染 HTML
//  5. status 从 draft 变为 published 时设置 published_at（若原本为空）
//  6. 失效旧 slug 缓存（slug 未变则失效当前 slug）
func (s *postService) Update(ctx context.Context, id uint64, input UpdatePostInput) (*model.Post, error) {
	post, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if post == nil {
		return nil, ErrNotFound
	}

	oldSlug := post.Slug

	if input.Title != "" {
		post.Title = input.Title
	}
	// Summary 允许置空，直接覆盖
	post.Summary = input.Summary
	if input.ContentMarkdown != "" {
		post.ContentMarkdown = input.ContentMarkdown
		post.ContentHTML = s.renderer.Render(input.ContentMarkdown)
	}
	if input.Slug != "" && input.Slug != post.Slug {
		exists, err := s.repo.ExistsBySlug(ctx, input.Slug, id)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, fmt.Errorf("%w: slug %q already exists", ErrConflict, input.Slug)
		}
		post.Slug = input.Slug
	}
	if input.Status != "" && input.Status != post.Status {
		if input.Status != "draft" && input.Status != "published" {
			return nil, fmt.Errorf("%w: invalid status %q", ErrInvalidInput, input.Status)
		}
		// draft → published：published_at 为空时设为当前时间
		// （published_at 记录首次发布时间，再次发布不更新）
		if input.Status == "published" && post.PublishedAt == nil {
			now := time.Now()
			post.PublishedAt = &now
		}
		post.Status = input.Status
	}

	post.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, post); err != nil {
		return nil, err
	}

	// 失效旧 slug 缓存（slug 未变时 oldSlug == post.Slug，等价于失效当前 slug）
	s.invalidateCache(ctx, oldSlug)
	return post, nil
}

// Delete 删除文章。
// 存在性检查后删除 DB 记录，并失效缓存。
func (s *postService) Delete(ctx context.Context, id uint64) error {
	post, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if post == nil {
		return ErrNotFound
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	s.invalidateCache(ctx, post.Slug)
	return nil
}

// GetByID 获取文章（管理用，含草稿）。
func (s *postService) GetByID(ctx context.Context, id uint64) (*model.Post, error) {
	post, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if post == nil {
		return nil, ErrNotFound
	}
	return post, nil
}

// GetPublishedBySlug 获取已发布文章详情（走缓存）。
//
// 流程：
//  1. 查缓存 → 命中则反序列化返回
//  2. 未命中查 DB → 校验 status=published（draft 返回 ErrNotFound）
//  3. 写缓存（序列化为 JSON，ttl=0 用 Cache 实现的默认 TTL）
//  4. 返回
//
// 缓存反序列化失败或 Cache 系统错误时降级查 DB，不影响业务可用性。
func (s *postService) GetPublishedBySlug(ctx context.Context, slug string) (*model.Post, error) {
	key := cacheKey(slug)

	if raw, err := s.cache.Get(ctx, key); err == nil && raw != "" {
		var post model.Post
		if json.Unmarshal([]byte(raw), &post) == nil {
			return &post, nil
		}
		// 反序列化失败（缓存损坏），继续查 DB
	} else if err != nil && !errors.Is(err, redis.Nil) {
		// 非 miss 的缓存错误，继续查 DB（降级）
	}

	post, err := s.repo.GetBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if post == nil || post.Status != "published" {
		return nil, ErrNotFound
	}

	// 写缓存（失败不影响响应）
	if data, mErr := json.Marshal(post); mErr == nil {
		_ = s.cache.Set(ctx, key, string(data), 0)
	}

	return post, nil
}

// ListPublished 返回已发布文章列表（分页）。
// 不走缓存（分页参数组合多，命中率低，spec D4 明确只缓存公开详情）。
func (s *postService) ListPublished(ctx context.Context, offset, limit int) ([]model.Post, int64, error) {
	return s.repo.ListPublished(ctx, offset, limit)
}

// ListAll 返回全部文章列表（含草稿，管理用，分页 + status 过滤）。
func (s *postService) ListAll(ctx context.Context, offset, limit int, status string) ([]model.Post, int64, error) {
	return s.repo.ListAll(ctx, offset, limit, status)
}

// invalidateCache 失效指定 slug 的文章详情缓存。
// Del 不存在的 key 返回 nil，无副作用。
func (s *postService) invalidateCache(ctx context.Context, slug string) {
	_ = s.cache.Del(ctx, cacheKey(slug))
}

// cacheKey 构造文章详情的缓存 key。
// 约定：post:slug:{slug}，与 spec D4 一致。
func cacheKey(slug string) string {
	return "post:slug:" + slug
}

// nonAlphanumeric 匹配连续的非小写字母数字字符（含中文、标点、空格）。
// 用于 slug 生成时将非 URL 安全字符替换为 -。
var nonAlphanumeric = regexp.MustCompile(`[^a-z0-9]+`)

// generateSlug 将 title 转为 URL 友好的 slug。
//
// 规则：转小写 → 非字母数字（含中文）转为 - → 去首尾 - → 截断到 200 字符。
// 中文等非 ASCII 字符会被替换为 -，因为 slug 仅允许 a-z0-9-（URL 安全）。
// 若结果为空（如标题全为中文），回退为 "post"。
func generateSlug(title string) string {
	s := strings.ToLower(title)
	s = nonAlphanumeric.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 200 {
		s = s[:200]
	}
	if s == "" {
		s = "post"
	}
	return s
}

// appendRandomSuffix 在 slug 末尾追加 -xxxx（4 位 hex 随机串）。
// 用于自动生成 slug 冲突时生成新 slug。
// 追加前会先截断 slug 到 195 字符，确保追加后不超过 200。
func appendRandomSuffix(slug string) string {
	const maxBase = 200 - 5 // 5 = 1（"-"）+ 4（随机串）
	if len(slug) > maxBase {
		slug = slug[:maxBase]
	}
	b := make([]byte, 2) // 2 字节 = 4 hex 字符
	if _, err := rand.Read(b); err != nil {
		// 极小概率失败，用时间戳兜底
		return fmt.Sprintf("%s-%04d", slug, time.Now().UnixNano()%10000)
	}
	return fmt.Sprintf("%s-%s", slug, hex.EncodeToString(b))
}
