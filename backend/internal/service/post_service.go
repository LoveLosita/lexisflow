package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// PostService 定义文章业务逻辑接口。
//
// 依赖倒置：本接口依赖 repository.PostRepository / repository.TagRepository /
// repository.SiteInfoRepository、MarkdownRenderer、Cache、*cacheLoader 四个抽象，
// 具体实现由 fx 装配阶段注入，service 包不感知具体类型。
type PostService interface {
	Create(ctx context.Context, input CreatePostInput) (*model.Post, error)
	Update(ctx context.Context, id uint64, input UpdatePostInput) (*model.Post, error)
	Delete(ctx context.Context, id uint64) error
	GetByID(ctx context.Context, id uint64) (*model.Post, error)
	// GetByIDForAdmin 返回管理端文章详情（含草稿），返回完整 PostDetail DTO
	// （含 toc/read_time/tags，author 由 site_info 注入，编辑器可忽略）。
	// 不走缓存（管理端实时性要求，spec 缓存策略将 /api/admin/* 列入不缓存清单）。
	GetByIDForAdmin(ctx context.Context, id uint64) (*PostDetail, error)
	// GetPublishedBySlug 返回已发布文章详情（走缓存，缓存完整 PostDetail DTO）。
	GetPublishedBySlug(ctx context.Context, slug string) (*PostDetail, error)
	// ListPublished 返回已发布文章列表（轻量 DTO，不走缓存）。
	// sort: recent（默认，按 published_at 倒序）/ popular（暂按最近发布近似，spec C7）。
	// tag: 按 tag slug 筛选，为空时不筛选。
	ListPublished(ctx context.Context, offset, limit int, sort, tag string) ([]PostListItem, int64, error)
	// ListAll 返回全部文章列表（含草稿，管理用，轻量 DTO，不走缓存）。
	// status: 按状态筛选；q: 搜索标题/摘要；tag: 按 tag slug 筛选。均可空。
	ListAll(ctx context.Context, offset, limit int, status, q, tag string) ([]PostListItem, int64, error)
	// Archive 返回按年份分组的归档（走缓存，不分页）。
	Archive(ctx context.Context) ([]ArchiveYear, error)
	// Related 返回与指定文章共享标签最多的 N 篇相关文章（走缓存，排除自身）。
	// 无标签时回退到最近发布的 N 篇。
	Related(ctx context.Context, slug string, limit int) ([]PostListItem, error)
}

// CreatePostInput 是创建文章的输入。
// Tags 为标签名称数组（spec POST /api/admin/posts 请求体），为空时不关联任何标签。
type CreatePostInput struct {
	Title           string
	Summary         string
	ContentMarkdown string
	Slug            string   // 可选，为空时自动从 title 生成
	Status          string   // draft | published；为空时默认 draft
	Tags            []string // 可选，标签名称数组
}

// UpdatePostInput 是更新文章的输入。
//
// 字段更新策略：
//   - Title / ContentMarkdown / Slug / Status：非空时才更新（避免误清空 NOT NULL 字段）；
//   - Summary：直接覆盖（允许置空，spec 中 summary 可为 NULL）；
//   - Tags：为 nil 时表示不更新 tags；为非 nil 空切片表示清空 tags；
//     为非 nil 非空切片表示同步为该集合（保留交集，新增/删除差异）。
//
// controller 层负责解析 JSON 并填充此结构；若需 PATCH 语义（区分"未传"与"传空"），
// 应在 controller 层用 *string / *[]string 解析后转换为本结构。
type UpdatePostInput struct {
	Title           string
	Summary         string
	ContentMarkdown string
	Slug            string
	Status          string
	Tags            []string
}

type postService struct {
	repo         repository.PostRepository
	tagRepo      repository.TagRepository
	siteInfoRepo repository.SiteInfoRepository
	renderer     MarkdownRenderer
	cache        Cache
	loader       *cacheLoader
}

// NewPostService 构造一个 PostService 实现。
//
// 内部基于 cache 构造 *cacheLoader（包内私有，调用方无需传入）。
// 写缓存时调用 Cache.Set(ctx, key, value, 0)，ttl=0 由 Cache 实现使用自身默认 TTL
// （redisCache 在 NewRedisCache 时传入 ttl），service 层不感知具体 TTL（依赖倒置）。
func NewPostService(
	repo repository.PostRepository,
	tagRepo repository.TagRepository,
	siteInfoRepo repository.SiteInfoRepository,
	renderer MarkdownRenderer,
	cache Cache,
) PostService {
	return &postService{
		repo:         repo,
		tagRepo:      tagRepo,
		siteInfoRepo: siteInfoRepo,
		renderer:     renderer,
		cache:        cache,
		loader:       NewCacheLoader(cache),
	}
}

// Create 创建文章。
//
// 流程：
//  1. 校验 title / content_markdown 非空，status 合法
//  2. 生成 slug：input.Slug 非空用指定值（冲突返回 ErrConflict），
//     为空则自动生成（冲突时追加 -xxxx 随机串重试，最多 3 次）
//  3. markdown 渲染为 HTML
//  4. 计算 read_time（spec C2）+ 生成 toc JSON（spec C3）
//  5. status=published 时设置 published_at
//  6. 写 DB
//  7. 同步 tags（FindOrCreateByNames + SyncPostTags）
//  8. 失效缓存（事务后执行，避免缓存清了但 DB 回滚）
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
		ReadTime:        calculateReadTime(input.ContentMarkdown),
		Toc:             generateToc(input.ContentMarkdown),
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if status == "published" {
		post.PublishedAt = &now
	}

	if err := s.repo.Create(ctx, post); err != nil {
		return nil, err
	}

	// 同步 tags（GORM PostTag 钩子会自动失效缓存）
	_ = s.syncTags(ctx, post.ID, input.Tags)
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
//  4. content_markdown 变更时重新渲染 HTML + 重算 read_time + 重生成 toc
//  5. status 从 draft 变为 published 时设置 published_at（若原本为空）
//  6. 同步 tags（若 input.Tags 非 nil）
//
// 缓存失效由 GORM After* 钩子自动触发（Post AfterUpdate + PostTag AfterCreate/Delete），
// service 层无需手动调用 Del，业务逻辑与缓存解耦。
func (s *postService) Update(ctx context.Context, id uint64, input UpdatePostInput) (*model.Post, error) {
	post, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if post == nil {
		return nil, ErrNotFound
	}

	if input.Title != "" {
		post.Title = input.Title
	}
	// Summary 允许置空，直接覆盖
	post.Summary = input.Summary
	if input.ContentMarkdown != "" {
		post.ContentMarkdown = input.ContentMarkdown
		post.ContentHTML = s.renderer.Render(input.ContentMarkdown)
		post.ReadTime = calculateReadTime(input.ContentMarkdown)
		post.Toc = generateToc(input.ContentMarkdown)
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

	// 同步 tags（input.Tags 为 nil 表示不更新，跳过；GORM 钩子会自动失效缓存）
	if input.Tags != nil {
		_ = s.syncTags(ctx, post.ID, input.Tags)
	}
	return post, nil
}

// Delete 删除文章。
// 存在性检查后删除 DB 记录，缓存失效由 GORM AfterDelete 钩子自动触发。
func (s *postService) Delete(ctx context.Context, id uint64) error {
	post, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if post == nil {
		return ErrNotFound
	}

	return s.repo.Delete(ctx, id)
}

// GetByID 获取文章（管理用，含草稿）。
// 注：管理端详情接口由 controller 直接返回 model.Post（含 tags 由 controller 装配），
// 本方法只返回原始 post，不走缓存。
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

// GetByIDForAdmin 返回管理端文章详情（含草稿），构造完整 PostDetail DTO。
//
// 与 GetByID 的区别：返回 PostDetail（含 tags 联表 / toc 反序列化 / author 注入），
// 满足 spec 第 15 接口"全字段 + tags"要求。不走缓存（管理端实时性要求）。
// 复用 buildPostDetail 构造逻辑；author 字段对编辑器无意义，前端可忽略。
func (s *postService) GetByIDForAdmin(ctx context.Context, id uint64) (*PostDetail, error) {
	post, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if post == nil {
		return nil, ErrNotFound
	}
	return s.buildPostDetail(ctx, post)
}

// GetPublishedBySlug 获取已发布文章详情（走缓存）。
//
// 缓存 value 是完整 PostDetail DTO（含 toc/read_time/author/tags），而非 model.Post
// （spec 缓存策略章节明确要求缓存完整响应 DTO，避免丢失 author/tags 字段）。
//
// 流程：
//  1. cacheLoader.GetOrLoad(postKey(slug)) → 命中则反序列化为 PostDetail 返回
//  2. load 闭包：postRepo.GetBySlug 取 post（未找到/draft 返回 ErrNotFound）
//     → tagRepo.ListByPostID 取 tags → siteInfoRepo.GetSingleton 取 author
//     → 构造 PostDetail DTO → 序列化为 JSON 返回
//  3. 命中时反序列化为 PostDetail 返回
//
// Redis 故障时 cacheLoader 内部降级直查 DB（不写缓存），不影响业务可用性。
func (s *postService) GetPublishedBySlug(ctx context.Context, slug string) (*PostDetail, error) {
	key := postKey(slug)
	raw, err := s.loader.GetOrLoad(ctx, key, 0, func(ctx context.Context) (string, error) {
		post, err := s.repo.GetBySlug(ctx, slug)
		if err != nil {
			return "", err
		}
		if post == nil || post.Status != "published" {
			return "", ErrNotFound
		}
		detail, err := s.buildPostDetail(ctx, post)
		if err != nil {
			return "", err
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

	var detail PostDetail
	if jErr := json.Unmarshal([]byte(raw), &detail); jErr != nil {
		// 缓存损坏：降级直查 DB（不走 loader 的写缓存，避免循环）
		post, err := s.repo.GetBySlug(ctx, slug)
		if err != nil {
			return nil, err
		}
		if post == nil || post.Status != "published" {
			return nil, ErrNotFound
		}
		return s.buildPostDetail(ctx, post)
	}
	return &detail, nil
}

// ListPublished 返回已发布文章列表（轻量 DTO，不走缓存）。
//
// sort=recent：按 published_at 倒序（默认）；sort=popular：暂按最近发布近似（spec C7）。
// tag 非空：调 postRepo.ListPublishedByTagSlug 筛选；为空：调 postRepo.ListPublished。
// 每篇文章需加载 tags（service 层循环调 tagRepo.ListByPostID，文章量级小可接受）。
func (s *postService) ListPublished(ctx context.Context, offset, limit int, sort, tag string) ([]PostListItem, int64, error) {
	var posts []model.Post
	var total int64
	var err error
	if tag != "" {
		posts, total, err = s.repo.ListPublishedByTagSlug(ctx, offset, limit, tag)
	} else {
		posts, total, err = s.repo.ListPublished(ctx, offset, limit)
	}
	if err != nil {
		return nil, 0, err
	}
	// sort=popular 暂与 recent 相同（spec C7，无阅读量统计）
	return s.toPostListItems(ctx, posts), total, nil
}

// ListAll 返回全部文章列表（含草稿，管理用，轻量 DTO，不走缓存）。
//
// status/q/tag 三参数均可空（空表示不筛选），由 repo.ListAllWithFilters 统一处理。
func (s *postService) ListAll(ctx context.Context, offset, limit int, status, q, tag string) ([]PostListItem, int64, error) {
	posts, total, err := s.repo.ListAllWithFilters(ctx, offset, limit, status, q, tag)
	if err != nil {
		return nil, 0, err
	}
	return s.toPostListItems(ctx, posts), total, nil
}

// Archive 返回按年份分组的归档（走缓存，不分页）。
//
// load：取所有已发布文章 → 按年份分组 → 年份倒序 → 组内 published_at 倒序 → 构造 DTO。
func (s *postService) Archive(ctx context.Context) ([]ArchiveYear, error) {
	key := archiveKey()
	raw, err := s.loader.GetOrLoad(ctx, key, 0, func(ctx context.Context) (string, error) {
		// 取所有已发布文章（offset=0, limit=极大值，等价全量）
		posts, _, err := s.repo.ListPublished(ctx, 0, 100000)
		if err != nil {
			return "", err
		}
		years := s.groupByYear(posts)
		data, mErr := json.Marshal(years)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}
	var years []ArchiveYear
	if jErr := json.Unmarshal([]byte(raw), &years); jErr != nil {
		// 缓存损坏：降级直查 DB
		posts, _, dErr := s.repo.ListPublished(ctx, 0, 100000)
		if dErr != nil {
			return nil, dErr
		}
		return s.groupByYear(posts), nil
	}
	return years, nil
}

// Related 返回与指定文章共享标签最多的 N 篇相关文章（走缓存，排除自身）。
//
// load：
//  1. 取当前文章的 tags
//  2. 对每个 tag 调 ListPublishedByTagSlug 取该 tag 下已发布文章（排除自身）
//  3. 合并去重，按共享标签数（出现次数）倒序排序，取 limit 篇
//  4. 无标签时回退到最近发布的 limit 篇（ListPublished）
//
// 简化方案（KISS）：service 层组合现有 repo 方法，不新增 ListRelatedByTags。
// N+1 查询（N=当前文章标签数，通常 ≤5），文章量级小可接受。
func (s *postService) Related(ctx context.Context, slug string, limit int) ([]PostListItem, error) {
	if limit <= 0 {
		limit = 5
	}
	key := postRelatedKey(slug, limit)
	raw, err := s.loader.GetOrLoad(ctx, key, 0, func(ctx context.Context) (string, error) {
		items, lErr := s.loadRelated(ctx, slug, limit)
		if lErr != nil {
			return "", lErr
		}
		data, mErr := json.Marshal(items)
		if mErr != nil {
			return "", mErr
		}
		return string(data), nil
	})
	if err != nil {
		return nil, err
	}
	var items []PostListItem
	if jErr := json.Unmarshal([]byte(raw), &items); jErr != nil {
		// 缓存损坏：降级直查 DB
		return s.loadRelated(ctx, slug, limit)
	}
	return items, nil
}

// loadRelated 实现 Related 的 load 逻辑（无缓存）。
// 当前文章不存在时返回 ErrNotFound。
func (s *postService) loadRelated(ctx context.Context, slug string, limit int) ([]PostListItem, error) {
	current, err := s.repo.GetBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if current == nil || current.Status != "published" {
		return nil, ErrNotFound
	}

	tags, err := s.tagRepo.ListByPostID(ctx, current.ID)
	if err != nil {
		return nil, err
	}

	if len(tags) == 0 {
		// 无标签：回退到最近发布的 limit 篇（排除自身）
		posts, _, err := s.repo.ListPublished(ctx, 0, limit+1)
		if err != nil {
			return nil, err
		}
		result := make([]model.Post, 0, limit)
		for _, p := range posts {
			if p.ID == current.ID {
				continue
			}
			result = append(result, p)
			if len(result) >= limit {
				break
			}
		}
		return s.toPostListItems(ctx, result), nil
	}

	// 有标签：对每个 tag 取该 tag 下已发布文章（排除自身），合并去重，按共享标签数排序
	// postScore: postID → 共享标签数
	postScore := make(map[uint64]int)
	postMap := make(map[uint64]model.Post)
	for _, t := range tags {
		// 取该 tag 下较多文章用于排序（limit*5 是粗略上限，避免漏掉高分文章）
		posts, _, err := s.repo.ListPublishedByTagSlug(ctx, 0, limit*5, t.Slug)
		if err != nil {
			return nil, err
		}
		for _, p := range posts {
			if p.ID == current.ID {
				continue
			}
			postScore[p.ID]++
			if _, ok := postMap[p.ID]; !ok {
				postMap[p.ID] = p
			}
		}
	}

	// 按共享标签数倒序，相同分数按 published_at 倒序
	type scored struct {
		post  model.Post
		score int
	}
	scoredList := make([]scored, 0, len(postScore))
	for id, sc := range postScore {
		scoredList = append(scoredList, scored{post: postMap[id], score: sc})
	}
	sort.Slice(scoredList, func(i, j int) bool {
		if scoredList[i].score != scoredList[j].score {
			return scoredList[i].score > scoredList[j].score
		}
		pi, pj := scoredList[i].post.PublishedAt, scoredList[j].post.PublishedAt
		if pi == nil {
			return false
		}
		if pj == nil {
			return true
		}
		return pi.After(*pj)
	})

	if len(scoredList) > limit {
		scoredList = scoredList[:limit]
	}
	result := make([]model.Post, 0, len(scoredList))
	for _, s2 := range scoredList {
		result = append(result, s2.post)
	}
	return s.toPostListItems(ctx, result), nil
}

// =============================================================================
// 辅助：构造 DTO
// =============================================================================

// buildPostDetail 构造完整 PostDetail DTO（含 toc 反序列化、author 注入、tags 装配）。
func (s *postService) buildPostDetail(ctx context.Context, post *model.Post) (*PostDetail, error) {
	toc := parseToc(post.Toc)
	tags := s.listTagsByPostID(ctx, post.ID)
	author := s.buildAuthor(ctx)

	return &PostDetail{
		ID:              post.ID,
		Title:           post.Title,
		Slug:            post.Slug,
		Summary:         post.Summary,
		ContentHTML:     post.ContentHTML,
		ContentMarkdown: post.ContentMarkdown,
		Status:          post.Status,
		PublishedAt:     post.PublishedAt,
		CreatedAt:       post.CreatedAt,
		UpdatedAt:       post.UpdatedAt,
		ReadTime:        post.ReadTime,
		Toc:             toc,
		Author:          author,
		Tags:            tags,
	}, nil
}

// toPostListItems 把 []model.Post 转为 []PostListItem（每篇加载 tags）。
// service 层循环调 tagRepo.ListByPostID（文章量级小可接受，spec KISS）。
func (s *postService) toPostListItems(ctx context.Context, posts []model.Post) []PostListItem {
	if len(posts) == 0 {
		return []PostListItem{}
	}
	items := make([]PostListItem, 0, len(posts))
	for i := range posts {
		p := posts[i]
		items = append(items, PostListItem{
			ID:          p.ID,
			Title:       p.Title,
			Slug:        p.Slug,
			Summary:     p.Summary,
			Status:      p.Status,
			PublishedAt: p.PublishedAt,
			UpdatedAt:   &p.UpdatedAt,
			ReadTime:    p.ReadTime,
			Tags:        s.listTagsByPostID(ctx, p.ID),
		})
	}
	return items
}

// listTagsByPostID 取文章的 tags 并转为 []PostTagItem。
// tagRepo 为 nil 时返回空切片（兼容无 tag 依赖的测试场景）。
func (s *postService) listTagsByPostID(ctx context.Context, postID uint64) []PostTagItem {
	if s.tagRepo == nil {
		return []PostTagItem{}
	}
	tags, err := s.tagRepo.ListByPostID(ctx, postID)
	if err != nil {
		return []PostTagItem{}
	}
	return toPostTagItems(tags)
}

// listTagSlugsByPostID 取文章的 tag slug 列表（用于缓存失效判断）。
func (s *postService) listTagSlugsByPostID(ctx context.Context, postID uint64) []string {
	if s.tagRepo == nil {
		return nil
	}
	tags, err := s.tagRepo.ListByPostID(ctx, postID)
	if err != nil {
		return nil
	}
	slugs := make([]string, 0, len(tags))
	for _, t := range tags {
		slugs = append(slugs, t.Slug)
	}
	return slugs
}

// buildAuthor 从 site_info 构造 Author DTO。
// siteInfo 不存在时返回 nil（前端容错处理 null）。
func (s *postService) buildAuthor(ctx context.Context) *Author {
	if s.siteInfoRepo == nil {
		return nil
	}
	si, err := s.siteInfoRepo.GetSingleton(ctx)
	if err != nil || si == nil {
		return nil
	}
	author := &Author{
		Name:   si.AuthorName,
		Role:   derefStr(si.AuthorRole),
		Avatar: derefStr(si.AuthorAvatar),
		Bio:    parseBio(si.AuthorBio),
		Social: AuthorSocial{
			Github:  derefStr(si.SocialGithub),
			Twitter: derefStr(si.SocialTwitter),
			Email:   derefStr(si.SocialEmail),
		},
	}
	return author
}

// syncTags 同步文章-标签关联：tagNames → []model.Tag（FindOrCreateByNames）→ SyncPostTags。
// 返回实际关联的 tag slug 列表（用于缓存失效）。
// tagRepo 为 nil 或 tagNames 为空时跳过，返回 nil。
func (s *postService) syncTags(ctx context.Context, postID uint64, tagNames []string) []string {
	if s.tagRepo == nil || len(tagNames) == 0 {
		return nil
	}
	// 构造 []model.Tag（仅 Name + Slug，slug 由 service 层生成）
	tags := make([]model.Tag, 0, len(tagNames))
	for _, name := range tagNames {
		tags = append(tags, model.Tag{
			Name: name,
			Slug: generateTagSlug(name),
		})
	}
	resolved, err := s.tagRepo.FindOrCreateByNames(ctx, tags)
	if err != nil {
		return nil
	}
	tagIDs := make([]uint64, 0, len(resolved))
	slugs := make([]string, 0, len(resolved))
	for _, t := range resolved {
		tagIDs = append(tagIDs, t.ID)
		slugs = append(slugs, t.Slug)
	}
	_ = s.tagRepo.SyncPostTags(ctx, postID, tagIDs)
	return slugs
}

// =============================================================================
// 辅助：缓存失效（事务后执行）
// =============================================================================

// invalidateOnCreate 失效 Create 后的缓存：
//   - 归档（新文章若为 published 会出现在归档）
//   - 标签云（新关联的标签 count 变化）
//   - 各关联标签的详情 + 文章列表
func (s *postService) invalidateOnCreate(ctx context.Context, tagSlugs []string) {
	_ = s.cache.Del(ctx, archiveKey())
	if len(tagSlugs) == 0 {
		return
	}
	_ = s.cache.Del(ctx, tagsCloudKey())
	for _, slug := range tagSlugs {
		_ = s.cache.Del(ctx, tagDetailKey(slug))
		_ = s.cache.DeleteByPattern(ctx, tagPostsPattern(slug))
	}
}

// invalidateOnUpdate 失效 Update 后的缓存：
//   - 文章详情（旧/新 slug）
//   - 相关文章（旧/新 slug 的 related pattern）
//   - 归档
//   - tags 变更时：标签云 + 旧/新标签详情/列表 + 全量相关文章（标签变了影响所有相关文章）
func (s *postService) invalidateOnUpdate(ctx context.Context, oldSlug, newSlug string, oldTagSlugs, newTagSlugs []string, tagsChanged bool) {
	_ = s.cache.Del(ctx, postKey(oldSlug))
	if oldSlug != newSlug {
		_ = s.cache.Del(ctx, postKey(newSlug))
	}
	_ = s.cache.DeleteByPattern(ctx, postRelatedPattern(oldSlug))
	if oldSlug != newSlug {
		_ = s.cache.DeleteByPattern(ctx, postRelatedPattern(newSlug))
	}
	_ = s.cache.Del(ctx, archiveKey())

	if !tagsChanged {
		return
	}
	_ = s.cache.Del(ctx, tagsCloudKey())
	// 旧标签 + 新标签的详情/列表
	for _, slug := range unionStringSlices(oldTagSlugs, newTagSlugs) {
		_ = s.cache.Del(ctx, tagDetailKey(slug))
		_ = s.cache.DeleteByPattern(ctx, tagPostsPattern(slug))
	}
	// 全量失效相关文章缓存（标签变了影响所有文章的相关推荐）
	_ = s.cache.DeleteByPattern(ctx, allPostRelatedPattern())
}

// invalidateOnDelete 失效 Delete 后的缓存：
//   - 文章详情 + 相关文章 + 归档
//   - 标签云 + 该文章关联标签的详情/列表
func (s *postService) invalidateOnDelete(ctx context.Context, slug string, tagSlugs []string) {
	_ = s.cache.Del(ctx, postKey(slug))
	_ = s.cache.DeleteByPattern(ctx, postRelatedPattern(slug))
	_ = s.cache.Del(ctx, archiveKey())
	if len(tagSlugs) == 0 {
		return
	}
	_ = s.cache.Del(ctx, tagsCloudKey())
	for _, slug := range tagSlugs {
		_ = s.cache.Del(ctx, tagDetailKey(slug))
		_ = s.cache.DeleteByPattern(ctx, tagPostsPattern(slug))
	}
}

// =============================================================================
// 辅助：read_time / toc 计算
// =============================================================================

// calculateReadTime 估算阅读时间（分钟）。
//
// 简化方案（spec C2）：总 unicode 字符数 / 400，最小 1。
// 中文按字符数 / 300、英文按单词数 / 200 的精确方案需区分中英文字符，
// 这里取混合估算 /400（中英文加权平均的折中），实现简单且与 spec 量级一致。
// 未来若需更精确可改为按 rune 类型区分中英文。
func calculateReadTime(content string) int {
	runeCount := len([]rune(content))
	minutes := runeCount / 400
	if minutes < 1 {
		minutes = 1
	}
	return minutes
}

// headingRe 匹配 markdown H1-H3 标题行（多行模式）。
// 捕获组 1：# 数量（1-3）；捕获组 2：标题文本。
var headingRe = regexp.MustCompile(`(?m)^(\#{1,3})\s+(.+?)\s*$`)

// generateToc 从 markdown 提取 H1-H3 标题，生成 toc JSON 字符串。
// 返回 *string：无标题时返回 nil（库中存 NULL）。
func generateToc(markdown string) *string {
	matches := headingRe.FindAllStringSubmatch(markdown, -1)
	if len(matches) == 0 {
		return nil
	}
	items := make([]TocItem, 0, len(matches))
	for _, m := range matches {
		level := len(m[1])
		text := m[2]
		items = append(items, TocItem{
			ID:    tocID(text),
			Text:  text,
			Level: level,
		})
	}
	data, err := json.Marshal(items)
	if err != nil {
		return nil
	}
	s := string(data)
	return &s
}

// parseToc 把库中的 toc JSON 字符串反序列化为 []TocItem。
// nil 或解析失败时返回空切片（不报错，前端按无目录处理）。
func parseToc(toc *string) []TocItem {
	if toc == nil || *toc == "" {
		return []TocItem{}
	}
	var items []TocItem
	if err := json.Unmarshal([]byte(*toc), &items); err != nil {
		return []TocItem{}
	}
	return items
}

// tocID 把标题文本转为锚点 id。
//
// 算法与 gomarkdown 内部的 sanitizeHeadingID 完全一致（parser/block.go），
// 确保 generateToc 生成的 id 与 gomarkdown 渲染出的 <hN id="..."> 一致，
// 前端 TOC 锚点跳转才能命中。
//
// 算法：遍历每个 rune，字母/数字转小写追加（前面如有分隔标记则先加 -），
// 其他字符标记为分隔。空结果返回 "empty"。
//
// 注意：gomarkdown 的 unicode.IsLetter 对中文返回 true，故中文标题会保留
// 原字符作为 id（如 "测试" → "测试"），与浏览器原生 anchor 跳转兼容。
func tocID(text string) string {
	var anchorName []rune
	var futureDash bool
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			if futureDash && len(anchorName) > 0 {
				anchorName = append(anchorName, '-')
			}
			futureDash = false
			anchorName = append(anchorName, unicode.ToLower(r))
		default:
			futureDash = true
		}
	}
	if len(anchorName) == 0 {
		return "empty"
	}
	return string(anchorName)
}

// =============================================================================
// 辅助：归档分组
// =============================================================================

// groupByYear 把已发布文章按 published_at 的年份分组，年份倒序，组内 published_at 倒序。
// 无 published_at 的文章跳过（已发布文章理论上均有 published_at，防御性处理）。
func (s *postService) groupByYear(posts []model.Post) []ArchiveYear {
	yearMap := make(map[int][]model.Post)
	for _, p := range posts {
		if p.PublishedAt == nil {
			continue
		}
		year := p.PublishedAt.Year()
		yearMap[year] = append(yearMap[year], p)
	}
	years := make([]ArchiveYear, 0, len(yearMap))
	for y, ps := range yearMap {
		sort.Slice(ps, func(i, j int) bool {
			if ps[i].PublishedAt == nil || ps[j].PublishedAt == nil {
				return false
			}
			return ps[i].PublishedAt.After(*ps[j].PublishedAt)
		})
		years = append(years, ArchiveYear{
			Year:      y,
			PostCount: len(ps),
			Posts:     s.toPostListItems(context.Background(), ps),
		})
	}
	sort.Slice(years, func(i, j int) bool {
		return years[i].Year > years[j].Year
	})
	return years
}

// =============================================================================
// 辅助：字符串 / 集合工具
// =============================================================================

// derefStr 解引用 *string，nil 返回空字符串。
func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// parseBio 把 site_info.author_bio（JSON 字符串数组）反序列化为 []string。
// nil 或解析失败时返回 nil。
func parseBio(bio *string) []string {
	if bio == nil || *bio == "" {
		return nil
	}
	var arr []string
	if err := json.Unmarshal([]byte(*bio), &arr); err != nil {
		return nil
	}
	return arr
}

// toPostTagItems 把 []model.Tag 转为 []PostTagItem。
func toPostTagItems(tags []model.Tag) []PostTagItem {
	if len(tags) == 0 {
		return []PostTagItem{}
	}
	dtos := make([]PostTagItem, 0, len(tags))
	for _, t := range tags {
		dtos = append(dtos, PostTagItem{Name: t.Name, Slug: t.Slug})
	}
	return dtos
}

// equalStringSet 判断两个字符串切片作为集合是否相等（顺序无关）。
func equalStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]int, len(a))
	for _, s := range a {
		set[s]++
	}
	for _, s := range b {
		set[s]--
		if set[s] < 0 {
			return false
		}
	}
	return true
}

// unionStringSlices 取两个字符串切片的并集（去重）。
func unionStringSlices(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	result := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	for _, s := range b {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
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
