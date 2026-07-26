package service

import (
	"context"
	"errors"
	"path"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// =============================================================================
// 手写 Mock（不引入 testify/mock，遵循 KISS）
// =============================================================================

// mockPostRepository 是 PostRepository 的内存实现，用于单元测试。
// 通过 map 模拟 DB 行为，让 service 的真实逻辑跑起来。
//
// 错误注入策略：
//   - err：全局错误，所有方法返回此错误（向后兼容已有测试）；
//   - xxxErr：方法级错误，优先于全局 err，用于精准触发某一方法的失败分支
//     （例如测 Update 时 repo.Update 失败、但前置 GetByID 需成功）。
type mockPostRepository struct {
	posts  map[uint64]*model.Post // 主键索引
	slugs  map[string]*model.Post // slug 索引
	nextID uint64
	err    error // 全局错误（所有方法返回此错误）

	// tagPosts 为 tag slug → posts 列表的预填充映射，
	// 供 ListPublishedByTagSlug 在 tagSlug != "" 时返回（tag 服务 / Related 测试用）。
	tagPosts map[string][]model.Post

	// 方法级错误（优先于全局 err，为零值时不生效）
	createErr                 error
	updateErr                 error
	deleteErr                 error
	getByIDErr                error
	getBySlugErr              error
	listPublishedErr          error
	listAllErr                error
	existsBySlugErr           error
	listPublishedByTagSlugErr error
	searchPublishedErr        error
	countByStatusErr          error
	countCreatedBetweenErr    error

	// existsAlwaysTrue 为 true 时 ExistsBySlug 永远返回 true（除非 excludeID 匹配），
	// 用于触发 resolveSlug 自动生成 slug 时的重试上限分支。
	existsAlwaysTrue bool
}

func newMockPostRepository() *mockPostRepository {
	return &mockPostRepository{
		posts:    make(map[uint64]*model.Post),
		slugs:    make(map[string]*model.Post),
		tagPosts: make(map[string][]model.Post),
		nextID:   1,
	}
}

func (m *mockPostRepository) Create(_ context.Context, post *model.Post) error {
	if m.createErr != nil {
		return m.createErr
	}
	if m.err != nil {
		return m.err
	}
	post.ID = m.nextID
	m.nextID++
	m.posts[post.ID] = post
	m.slugs[post.Slug] = post
	return nil
}

func (m *mockPostRepository) Update(_ context.Context, post *model.Post) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	if m.err != nil {
		return m.err
	}
	if old, ok := m.posts[post.ID]; ok {
		delete(m.slugs, old.Slug)
	}
	m.posts[post.ID] = post
	m.slugs[post.Slug] = post
	return nil
}

func (m *mockPostRepository) Delete(_ context.Context, id uint64) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	if m.err != nil {
		return m.err
	}
	if post, ok := m.posts[id]; ok {
		delete(m.slugs, post.Slug)
		delete(m.posts, id)
	}
	return nil
}

func (m *mockPostRepository) GetByID(_ context.Context, id uint64) (*model.Post, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}
	if m.err != nil {
		return nil, m.err
	}
	post, ok := m.posts[id]
	if !ok {
		return nil, nil
	}
	// 返回副本而非 map 中的指针：调用方修改副本不应影响 mock 内部索引
	// （符合真实 DB 行为——查询返回独立对象）。否则 service.Update 修改
	// post.Slug 后，mock 的 slugs 索引会与新值不同步，无法正确释放旧 slug。
	cp := *post
	return &cp, nil
}

func (m *mockPostRepository) GetBySlug(_ context.Context, slug string) (*model.Post, error) {
	if m.getBySlugErr != nil {
		return nil, m.getBySlugErr
	}
	if m.err != nil {
		return nil, m.err
	}
	post, ok := m.slugs[slug]
	if !ok {
		return nil, nil
	}
	cp := *post
	return &cp, nil
}

func (m *mockPostRepository) ListPublished(_ context.Context, offset, limit int) ([]model.Post, int64, error) {
	if m.listPublishedErr != nil {
		return nil, 0, m.listPublishedErr
	}
	if m.err != nil {
		return nil, 0, m.err
	}
	var result []model.Post
	for _, p := range m.posts {
		if p.Status == "published" {
			result = append(result, *p)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].PublishedAt == nil || result[j].PublishedAt == nil {
			return false
		}
		return result[i].PublishedAt.After(*result[j].PublishedAt)
	})
	total := int64(len(result))
	return paginate(result, offset, limit), total, nil
}

func (m *mockPostRepository) ListAll(_ context.Context, offset, limit int, status string) ([]model.Post, int64, error) {
	if m.listAllErr != nil {
		return nil, 0, m.listAllErr
	}
	if m.err != nil {
		return nil, 0, m.err
	}
	var result []model.Post
	for _, p := range m.posts {
		if status == "" || p.Status == status {
			result = append(result, *p)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	total := int64(len(result))
	return paginate(result, offset, limit), total, nil
}

func (m *mockPostRepository) ExistsBySlug(_ context.Context, slug string, excludeID uint64) (bool, error) {
	if m.existsBySlugErr != nil {
		return false, m.existsBySlugErr
	}
	if m.err != nil {
		return false, m.err
	}
	if m.existsAlwaysTrue {
		// excludeID 匹配时仍返回 false（模拟"排除自身"语义）
		if excludeID > 0 {
			if post, ok := m.slugs[slug]; ok && post.ID == excludeID {
				return false, nil
			}
		}
		return true, nil
	}
	post, ok := m.slugs[slug]
	if !ok {
		return false, nil
	}
	if excludeID > 0 && post.ID == excludeID {
		return false, nil
	}
	return true, nil
}

// ListPublishedByTagSlug 在 tagSlug != "" 时从 tagPosts 预填充映射返回，
// 为空时回退到 ListPublished（兼容现有 post 服务测试）。
func (m *mockPostRepository) ListPublishedByTagSlug(_ context.Context, offset, limit int, tagSlug string) ([]model.Post, int64, error) {
	if m.listPublishedByTagSlugErr != nil {
		return nil, 0, m.listPublishedByTagSlugErr
	}
	if m.err != nil {
		return nil, 0, m.err
	}
	if tagSlug == "" {
		return m.ListPublished(context.Background(), offset, limit)
	}
	result := m.tagPosts[tagSlug]
	sort.Slice(result, func(i, j int) bool {
		if result[i].PublishedAt == nil || result[j].PublishedAt == nil {
			return false
		}
		return result[i].PublishedAt.After(*result[j].PublishedAt)
	})
	total := int64(len(result))
	return paginate(result, offset, limit), total, nil
}

// ListAllWithFilters 在 mock 中仅模拟 status 过滤，忽略 q/tag（Task 14 再补完整）。
func (m *mockPostRepository) ListAllWithFilters(_ context.Context, offset, limit int, status, q, tagSlug string) ([]model.Post, int64, error) {
	return m.ListAll(context.Background(), offset, limit, status)
}

// SearchPublished 模拟 LIKE 匹配 title + content_markdown（大小写不敏感），
// 按 published_at 倒序分页。与真实 SQL 行为一致：status='published' 才命中。
func (m *mockPostRepository) SearchPublished(_ context.Context, q string, offset, limit int) ([]model.Post, int64, error) {
	if m.searchPublishedErr != nil {
		return nil, 0, m.searchPublishedErr
	}
	if m.err != nil {
		return nil, 0, m.err
	}
	qLower := strings.ToLower(q)
	var result []model.Post
	for _, p := range m.posts {
		if p.Status != "published" {
			continue
		}
		if strings.Contains(strings.ToLower(p.Title), qLower) ||
			strings.Contains(strings.ToLower(p.ContentMarkdown), qLower) {
			result = append(result, *p)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].PublishedAt == nil || result[j].PublishedAt == nil {
			return false
		}
		return result[i].PublishedAt.After(*result[j].PublishedAt)
	})
	total := int64(len(result))
	return paginate(result, offset, limit), total, nil
}

// CountByStatus 模拟按 status 统计文章数；status 为空时统计全部。
func (m *mockPostRepository) CountByStatus(_ context.Context, status string) (int64, error) {
	if m.countByStatusErr != nil {
		return 0, m.countByStatusErr
	}
	if m.err != nil {
		return 0, m.err
	}
	var count int64
	for _, p := range m.posts {
		if status == "" || p.Status == status {
			count++
		}
	}
	return count, nil
}

// CountCreatedBetweenByStatus 模拟按 created_at 区间 + status 统计文章数；
// status 为空时不按状态筛选。区间为半开 [start, end)。
func (m *mockPostRepository) CountCreatedBetweenByStatus(_ context.Context, start, end time.Time, status string) (int64, error) {
	if m.countCreatedBetweenErr != nil {
		return 0, m.countCreatedBetweenErr
	}
	if m.err != nil {
		return 0, m.err
	}
	var count int64
	for _, p := range m.posts {
		if p.CreatedAt.Before(start) || !p.CreatedAt.Before(end) {
			continue
		}
		if status != "" && p.Status != status {
			continue
		}
		count++
	}
	return count, nil
}

// mockTagRepository 是 TagRepository 的内存实现，用于单元测试。
//
// 通过 map 模拟 DB 行为，让 service 的真实逻辑跑起来。
// 错误注入策略与 mockPostRepository 一致（err 全局 + xxxErr 方法级）。
type mockTagRepository struct {
	tags     map[uint64]*model.Tag  // 主键索引
	slugs    map[string]*model.Tag  // slug 索引
	names    map[string]*model.Tag  // name 索引（FindOrCreateByNames 用）
	postTags map[uint64][]model.Tag // postID → tags
	nextID   uint64
	err      error // 全局错误

	// 方法级错误（优先于全局 err）
	createErr              error
	getBySlugErr           error
	listAllErr             error
	listWithCountErr       error
	syncPostTagsErr        error
	listByPostIDErr        error
	countPostsByTagErr     error
	findOrCreateByNamesErr error
}

func newMockTagRepository() *mockTagRepository {
	return &mockTagRepository{
		tags:     make(map[uint64]*model.Tag),
		slugs:    make(map[string]*model.Tag),
		names:    make(map[string]*model.Tag),
		postTags: make(map[uint64][]model.Tag),
		nextID:   1,
	}
}

func (m *mockTagRepository) Create(_ context.Context, tag *model.Tag) error {
	if m.createErr != nil {
		return m.createErr
	}
	if m.err != nil {
		return m.err
	}
	tag.ID = m.nextID
	m.nextID++
	m.tags[tag.ID] = tag
	m.slugs[tag.Slug] = tag
	m.names[tag.Name] = tag
	return nil
}

func (m *mockTagRepository) GetBySlug(_ context.Context, slug string) (*model.Tag, error) {
	if m.getBySlugErr != nil {
		return nil, m.getBySlugErr
	}
	if m.err != nil {
		return nil, m.err
	}
	tag, ok := m.slugs[slug]
	if !ok {
		return nil, nil
	}
	cp := *tag
	return &cp, nil
}

func (m *mockTagRepository) ListAll(_ context.Context) ([]model.Tag, error) {
	if m.listAllErr != nil {
		return nil, m.listAllErr
	}
	if m.err != nil {
		return nil, m.err
	}
	result := make([]model.Tag, 0, len(m.tags))
	for _, t := range m.tags {
		result = append(result, *t)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result, nil
}

// ListWithCount 从 postTags 反推每个 tag 的 post 数量（忽略 status，mock 简化）。
func (m *mockTagRepository) ListWithCount(_ context.Context) ([]repository.TagWithCount, error) {
	if m.listWithCountErr != nil {
		return nil, m.listWithCountErr
	}
	if m.err != nil {
		return nil, m.err
	}
	counts := make(map[uint64]int64)
	for _, tags := range m.postTags {
		for _, t := range tags {
			counts[t.ID]++
		}
	}
	result := make([]repository.TagWithCount, 0, len(m.tags))
	for _, t := range m.tags {
		result = append(result, repository.TagWithCount{
			Name:  t.Name,
			Slug:  t.Slug,
			Count: counts[t.ID],
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Count != result[j].Count {
			return result[i].Count > result[j].Count
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

func (m *mockTagRepository) SyncPostTags(_ context.Context, postID uint64, tagIDs []uint64) error {
	if m.syncPostTagsErr != nil {
		return m.syncPostTagsErr
	}
	if m.err != nil {
		return m.err
	}
	tags := make([]model.Tag, 0, len(tagIDs))
	for _, id := range tagIDs {
		if t, ok := m.tags[id]; ok {
			tags = append(tags, *t)
		}
	}
	m.postTags[postID] = tags
	return nil
}

func (m *mockTagRepository) ListByPostID(_ context.Context, postID uint64) ([]model.Tag, error) {
	if m.listByPostIDErr != nil {
		return nil, m.listByPostIDErr
	}
	if m.err != nil {
		return nil, m.err
	}
	return m.postTags[postID], nil
}

func (m *mockTagRepository) CountPostsByTag(_ context.Context, tagID uint64) (int64, error) {
	if m.countPostsByTagErr != nil {
		return 0, m.countPostsByTagErr
	}
	if m.err != nil {
		return 0, m.err
	}
	var count int64
	for _, tags := range m.postTags {
		for _, t := range tags {
			if t.ID == tagID {
				count++
			}
		}
	}
	return count, nil
}

// FindOrCreateByNames 按 name 查找已有 tag（复用 ID），不存在则创建。
func (m *mockTagRepository) FindOrCreateByNames(_ context.Context, tags []model.Tag) ([]model.Tag, error) {
	if m.findOrCreateByNamesErr != nil {
		return nil, m.findOrCreateByNamesErr
	}
	if m.err != nil {
		return nil, m.err
	}
	result := make([]model.Tag, 0, len(tags))
	for _, t := range tags {
		if existing, ok := m.names[t.Name]; ok {
			result = append(result, *existing)
		} else {
			t.ID = m.nextID
			m.nextID++
			m.tags[t.ID] = &t
			m.slugs[t.Slug] = &t
			m.names[t.Name] = &t
			result = append(result, t)
		}
	}
	return result, nil
}

// mockSiteInfoRepository 是 SiteInfoRepository 的内存实现，用于单元测试。
type mockSiteInfoRepository struct {
	info *model.SiteInfo
	err  error
}

func newMockSiteInfoRepository() *mockSiteInfoRepository {
	return &mockSiteInfoRepository{}
}

func (m *mockSiteInfoRepository) GetSingleton(_ context.Context) (*model.SiteInfo, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.info, nil
}
func (m *mockSiteInfoRepository) Update(_ context.Context, si *model.SiteInfo) error {
	return m.err
}

// newPostServiceForTest 用统一的 mock 依赖构造 PostService，减少测试重复代码。
func newPostServiceForTest(repo *mockPostRepository, cache Cache) PostService {
	return NewPostService(repo, newMockTagRepository(), newMockSiteInfoRepository(), NewMarkdownRenderer(), cache)
}

// paginate 是 mock 用的分页辅助。
func paginate(items []model.Post, offset, limit int) []model.Post {
	if offset >= len(items) {
		return []model.Post{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

// mockCache 是 Cache 的内存实现，用于单元测试。
// 记录调用次数便于断言缓存命中/未命中行为。
//
// getErr 非 nil 时 Get 返回此错误（模拟缓存系统错误，非 miss），
// 用于覆盖 GetPublishedBySlug 中"非 miss 的缓存错误，继续查 DB（降级）"分支。
type mockCache struct {
	data   map[string]string
	gets   int
	sets   int
	dels   int
	getErr error
}

func newMockCache() *mockCache {
	return &mockCache{data: make(map[string]string)}
}

func (m *mockCache) Get(_ context.Context, key string) (string, error) {
	m.gets++
	if m.getErr != nil {
		return "", m.getErr
	}
	if v, ok := m.data[key]; ok {
		return v, nil
	}
	return "", redis.Nil
}

func (m *mockCache) Set(_ context.Context, key, value string, _ time.Duration) error {
	m.sets++
	m.data[key] = value
	return nil
}

func (m *mockCache) Del(_ context.Context, key string) error {
	m.dels++
	delete(m.data, key)
	return nil
}

// DeleteByPattern 用 path.Match 做 glob 匹配，删除所有匹配的 key。
// path.Match 的 `*` 不匹配 `/`，但缓存 key 用 `:` 分隔不含 `/`，故可正确工作。
func (m *mockCache) DeleteByPattern(_ context.Context, pattern string) error {
	m.dels++
	for k := range m.data {
		if matched, _ := path.Match(pattern, k); matched {
			delete(m.data, k)
		}
	}
	return nil
}

// =============================================================================
// 测试用例
// =============================================================================

func TestPostService_CreateDraft(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Hello World",
		ContentMarkdown: "# Hello",
		Status:          "draft",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if post.ID == 0 {
		t.Error("post ID should be set")
	}
	if post.Status != "draft" {
		t.Errorf("expected draft, got %s", post.Status)
	}
	if post.PublishedAt != nil {
		t.Error("draft should not have published_at")
	}
	if post.Slug != "hello-world" {
		t.Errorf("expected slug hello-world, got %s", post.Slug)
	}
	if post.ContentHTML == "" {
		t.Error("content_html should be rendered")
	}
}

func TestPostService_CreatePublished(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published Post",
		ContentMarkdown: "content",
		Status:          "published",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if post.Status != "published" {
		t.Errorf("expected published, got %s", post.Status)
	}
	if post.PublishedAt == nil {
		t.Error("published post should have published_at")
	}
}

func TestPostService_CreateDefaultStatus(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "No Status",
		ContentMarkdown: "content",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if post.Status != "draft" {
		t.Errorf("empty status should default to draft, got %s", post.Status)
	}
}

func TestPostService_CreateInvalidStatus(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
		Status:          "invalid",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestPostService_CreateMissingTitle(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Create(context.Background(), CreatePostInput{
		ContentMarkdown: "content",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput, got %v", err)
	}
}

func TestPostService_CreateSlugConflict_AutoGenerated(t *testing.T) {
	repo := newMockPostRepository()
	// 预填充一个 slug 占位
	existing := &model.Post{ID: 1, Slug: "hello-world", Title: "Old", Status: "draft"}
	repo.posts[1] = existing
	repo.slugs["hello-world"] = existing
	repo.nextID = 2

	svc := newPostServiceForTest(repo, NewNoopCache())

	post, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Hello World",
		ContentMarkdown: "content",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if post.Slug == "hello-world" {
		t.Error("slug should differ due to conflict")
	}
	if !strings.HasPrefix(post.Slug, "hello-world-") {
		t.Errorf("slug should have random suffix, got %s", post.Slug)
	}
}

func TestPostService_CreateSlugConflict_Specified(t *testing.T) {
	repo := newMockPostRepository()
	existing := &model.Post{ID: 1, Slug: "taken-slug", Title: "Old", Status: "draft"}
	repo.posts[1] = existing
	repo.slugs["taken-slug"] = existing

	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
		Slug:            "taken-slug",
	})
	if !errors.Is(err, ErrConflict) {
		t.Errorf("expected ErrConflict for specified slug, got %v", err)
	}
}

func TestPostService_UpdateNotFound(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Update(context.Background(), 999, UpdatePostInput{
		Status: "published",
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_UpdateToPublished(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
		Status:          "draft",
	})

	updated, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Status: "published",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.Status != "published" {
		t.Errorf("expected published, got %s", updated.Status)
	}
	if updated.PublishedAt == nil {
		t.Error("published post should have published_at")
	}
}

func TestPostService_UpdateContentRerender(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "old",
		Status:          "draft",
	})
	oldHTML := post.ContentHTML

	updated, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		ContentMarkdown: "# New Content",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.ContentHTML == oldHTML {
		t.Error("content_html should be re-rendered on update")
	}
	if updated.ContentMarkdown != "# New Content" {
		t.Errorf("content_markdown not updated, got %s", updated.ContentMarkdown)
	}
}

func TestPostService_UpdateSlugConflict(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	// 创建两篇文章
	p1, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "First",
		ContentMarkdown: "content",
	})
	_, _ = svc.Create(context.Background(), CreatePostInput{
		Title:           "Second",
		ContentMarkdown: "content",
	})

	// 尝试把 p1 的 slug 改成 p2 的 slug
	_, err := svc.Update(context.Background(), p1.ID, UpdatePostInput{
		Slug: "second",
	})
	if !errors.Is(err, ErrConflict) {
		t.Errorf("expected ErrConflict, got %v", err)
	}
}

func TestPostService_Delete(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
	})

	if err := svc.Delete(context.Background(), post.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 删除后 GetByID 应返回 ErrNotFound
	got, err := svc.GetByID(context.Background(), post.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound after delete, got %v", err)
	}
	if got != nil {
		t.Error("post should be deleted")
	}
}

func TestPostService_DeleteNotFound(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	err := svc.Delete(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_GetPublishedBySlug_DraftReturnsNotFound(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	svc.Create(context.Background(), CreatePostInput{
		Title:           "Draft",
		ContentMarkdown: "content",
		Status:          "draft",
	})

	_, err := svc.GetPublishedBySlug(context.Background(), "draft")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for draft, got %v", err)
	}
}

func TestPostService_GetPublishedBySlug_NotFound(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.GetPublishedBySlug(context.Background(), "nonexistent")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_GetPublishedBySlug_CacheMiss(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := newPostServiceForTest(repo, cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	if cache.gets != 0 {
		t.Errorf("expected 0 cache gets before access, got %d", cache.gets)
	}

	got, err := svc.GetPublishedBySlug(context.Background(), post.Slug)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != post.ID {
		t.Error("should return correct post")
	}
	// 未命中：1 次 Get（miss）+ 1 次 Set（写缓存）
	if cache.gets != 1 {
		t.Errorf("expected 1 cache get, got %d", cache.gets)
	}
	if cache.sets != 1 {
		t.Errorf("expected 1 cache set, got %d", cache.sets)
	}
}

func TestPostService_GetPublishedBySlug_CacheHit(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := newPostServiceForTest(repo, cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 第一次访问：miss → 查 DB → 写缓存
	svc.GetPublishedBySlug(context.Background(), post.Slug)
	if cache.gets != 1 || cache.sets != 1 {
		t.Fatalf("after first access: gets=%d sets=%d, want 1/1", cache.gets, cache.sets)
	}

	// 第二次访问：命中缓存，不查 DB，不再写缓存
	got, err := svc.GetPublishedBySlug(context.Background(), post.Slug)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != post.ID {
		t.Error("should return correct post from cache")
	}
	if cache.gets != 2 {
		t.Errorf("expected 2 cache gets, got %d", cache.gets)
	}
	if cache.sets != 1 {
		t.Errorf("cache should not be written on hit, expected 1 set, got %d", cache.sets)
	}
}

func TestPostService_UpdateInvalidatesCache(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := newPostServiceForTest(repo, cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 预热缓存
	svc.GetPublishedBySlug(context.Background(), post.Slug)

	// 更新应成功（缓存失效由 GORM 钩子触发，单元测试 mock 不模拟钩子，
	// 此处仅验证 Update 操作本身在缓存存在时仍正确执行）
	updated, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Title: "Updated Title",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.Title != "Updated Title" {
		t.Errorf("expected title Updated Title, got %s", updated.Title)
	}
}

func TestPostService_DeleteInvalidatesCache(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := newPostServiceForTest(repo, cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 预热缓存
	svc.GetPublishedBySlug(context.Background(), post.Slug)

	// 删除应成功（缓存失效由 GORM 钩子触发，单元测试 mock 不模拟钩子，
	// 此处仅验证 Delete 操作本身在缓存存在时仍正确执行）
	if err := svc.Delete(context.Background(), post.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 删除后 GetByID 应返回 ErrNotFound
	if _, err := svc.GetByID(context.Background(), post.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestPostService_ListPublished(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	// 创建 3 篇：2 篇已发布 + 1 篇草稿
	svc.Create(context.Background(), CreatePostInput{Title: "P1", ContentMarkdown: "c", Status: "published"})
	svc.Create(context.Background(), CreatePostInput{Title: "P2", ContentMarkdown: "c", Status: "published"})
	svc.Create(context.Background(), CreatePostInput{Title: "D1", ContentMarkdown: "c", Status: "draft"})

	posts, total, err := svc.ListPublished(context.Background(), 0, 10, "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total=2, got %d", total)
	}
	if len(posts) != 2 {
		t.Errorf("expected 2 posts, got %d", len(posts))
	}
}

func TestGenerateSlug(t *testing.T) {
	cases := []struct {
		title string
		want  string
	}{
		{"Hello World", "hello-world"},
		{"Hello, World!", "hello-world"},
		{"你好 World", "world"}, // 中文被替换为 -
		{"  Multiple   Spaces  ", "multiple-spaces"},
		{"UPPER CASE", "upper-case"},
		{"你好", "post"}, // 全中文回退为 post
	}
	for _, c := range cases {
		got := generateSlug(c.title)
		if got != c.want {
			t.Errorf("generateSlug(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

func TestAppendRandomSuffix(t *testing.T) {
	slug := appendRandomSuffix("hello")
	if !strings.HasPrefix(slug, "hello-") {
		t.Errorf("expected prefix hello-, got %s", slug)
	}
	// 应有 4 位 hex 后缀
	suffix := strings.TrimPrefix(slug, "hello-")
	if len(suffix) != 4 {
		t.Errorf("expected 4-char suffix, got %d: %s", len(suffix), suffix)
	}

	// 长 slug 应截断到 195 再追加
	long := strings.Repeat("a", 250)
	result := appendRandomSuffix(long)
	if len(result) > 200 {
		t.Errorf("result should not exceed 200 chars, got %d", len(result))
	}
}

// =============================================================================
// 补充测试：覆盖错误路径与边界分支（Task 17）
// =============================================================================

// --- Create 补充分支 ---

func TestPostService_CreateMissingContent(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Create(context.Background(), CreatePostInput{
		Title: "Test",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for missing content, got %v", err)
	}
}

func TestPostService_CreateRepoError(t *testing.T) {
	repo := newMockPostRepository()
	repo.createErr = errors.New("db connection lost")
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
	})
	if err == nil {
		t.Fatal("expected error when repo.Create fails, got nil")
	}
	if !strings.Contains(err.Error(), "db connection lost") {
		t.Errorf("expected wrapped repo error, got %v", err)
	}
}

func TestPostService_CreateSlugConflict_AutoRetriesExhausted(t *testing.T) {
	repo := newMockPostRepository()
	// ExistsBySlug 永远返回 true，触发自动生成 slug 重试上限（attempts >= 3）
	repo.existsAlwaysTrue = true
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Hello World",
		ContentMarkdown: "content",
	})
	if !errors.Is(err, ErrConflict) {
		t.Errorf("expected ErrConflict after retries exhausted, got %v", err)
	}
	if !strings.Contains(err.Error(), "still conflicts after retries") {
		t.Errorf("error message should mention retries, got %v", err)
	}
}

func TestPostService_CreateSlugConflict_ExistsBySlugError(t *testing.T) {
	repo := newMockPostRepository()
	repo.existsBySlugErr = errors.New("exists check failed")
	svc := newPostServiceForTest(repo, NewNoopCache())

	// 自动生成 slug 路径
	_, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Hello World",
		ContentMarkdown: "content",
	})
	if err == nil {
		t.Fatal("expected error when ExistsBySlug fails (auto slug), got nil")
	}
	if !strings.Contains(err.Error(), "exists check failed") {
		t.Errorf("expected wrapped existsBySlugErr, got %v", err)
	}
}

func TestPostService_CreateSpecifiedSlug_ExistsBySlugError(t *testing.T) {
	repo := newMockPostRepository()
	repo.existsBySlugErr = errors.New("exists check failed")
	svc := newPostServiceForTest(repo, NewNoopCache())

	// 用户指定 slug 路径
	_, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
		Slug:            "custom-slug",
	})
	if err == nil {
		t.Fatal("expected error when ExistsBySlug fails (specified slug), got nil")
	}
	if !strings.Contains(err.Error(), "exists check failed") {
		t.Errorf("expected wrapped existsBySlugErr, got %v", err)
	}
}

func TestPostService_CreateSpecifiedSlug_Success(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	// 用户指定 slug 且不冲突时，应直接使用该 slug
	post, err := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
		Slug:            "my-custom-slug",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if post.Slug != "my-custom-slug" {
		t.Errorf("expected slug my-custom-slug, got %s", post.Slug)
	}
}

// --- Update 补充分支 ---

func TestPostService_UpdateRepoGetError(t *testing.T) {
	repo := newMockPostRepository()
	repo.getByIDErr = errors.New("db down")
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Update(context.Background(), 1, UpdatePostInput{
		Title: "Updated",
	})
	if err == nil {
		t.Fatal("expected error when repo.GetByID fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped getByIDErr, got %v", err)
	}
}

func TestPostService_UpdateInvalidStatus(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
	})

	_, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Status: "archived",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for invalid status, got %v", err)
	}
}

func TestPostService_UpdateSlugChangeExistsBySlugError(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
	})

	repo.existsBySlugErr = errors.New("exists check failed")
	_, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Slug: "new-slug",
	})
	if err == nil {
		t.Fatal("expected error when ExistsBySlug fails on update, got nil")
	}
	if !strings.Contains(err.Error(), "exists check failed") {
		t.Errorf("expected wrapped existsBySlugErr, got %v", err)
	}
}

func TestPostService_UpdateRepoUpdateError(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
	})

	repo.updateErr = errors.New("update failed")
	_, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Title: "Updated",
	})
	if err == nil {
		t.Fatal("expected error when repo.Update fails, got nil")
	}
	if !strings.Contains(err.Error(), "update failed") {
		t.Errorf("expected wrapped updateErr, got %v", err)
	}
}

func TestPostService_UpdateSlugChange(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := newPostServiceForTest(repo, cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
	})
	oldSlug := post.Slug

	updated, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Slug: "brand-new-slug",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.Slug != "brand-new-slug" {
		t.Errorf("expected slug brand-new-slug, got %s", updated.Slug)
	}
	// 缓存失效由 GORM 钩子触发（单元测试 mock 不模拟钩子），
	// 此处验证旧 slug 在 repo 索引中已被释放
	if _, ok := repo.slugs[oldSlug]; ok {
		t.Error("old slug should be released in repo index")
	}
}

func TestPostService_UpdateSummaryOverwrite(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
		Summary:         "old summary",
	})

	// Summary 允许置空（直接覆盖语义）
	updated, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Summary: "",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.Summary != "" {
		t.Errorf("expected empty summary after overwrite, got %q", updated.Summary)
	}
}

// --- Delete 补充分支 ---

func TestPostService_DeleteRepoGetError(t *testing.T) {
	repo := newMockPostRepository()
	repo.getByIDErr = errors.New("db down")
	svc := newPostServiceForTest(repo, NewNoopCache())

	err := svc.Delete(context.Background(), 1)
	if err == nil {
		t.Fatal("expected error when repo.GetByID fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped getByIDErr, got %v", err)
	}
}

func TestPostService_DeleteRepoError(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
	})

	repo.deleteErr = errors.New("delete failed")
	err := svc.Delete(context.Background(), post.ID)
	if err == nil {
		t.Fatal("expected error when repo.Delete fails, got nil")
	}
	if !strings.Contains(err.Error(), "delete failed") {
		t.Errorf("expected wrapped deleteErr, got %v", err)
	}
}

// --- GetByID 补充分支 ---

func TestPostService_GetByID_Success(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	created, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Test",
		ContentMarkdown: "content",
		Status:          "draft",
	})

	got, err := svc.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != created.ID {
		t.Errorf("expected post ID %d, got %d", created.ID, got.ID)
	}
	if got.Title != "Test" {
		t.Errorf("expected title Test, got %s", got.Title)
	}
}

func TestPostService_GetByID_NotFound(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.GetByID(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_GetByID_RepoError(t *testing.T) {
	repo := newMockPostRepository()
	repo.getByIDErr = errors.New("db down")
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.GetByID(context.Background(), 1)
	if err == nil {
		t.Fatal("expected error when repo.GetByID fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped getByIDErr, got %v", err)
	}
}

// --- GetPublishedBySlug 补充分支（缓存降级） ---

func TestPostService_GetPublishedBySlug_CacheCorrupted(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := newPostServiceForTest(repo, cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 注入损坏的缓存值（无效 JSON），应触发反序列化失败 → 降级查 DB
	cache.data[postKey(post.Slug)] = "not-valid-json"

	got, err := svc.GetPublishedBySlug(context.Background(), post.Slug)
	if err != nil {
		t.Fatalf("should fall back to DB on corrupt cache, got error: %v", err)
	}
	if got.ID != post.ID {
		t.Errorf("should return correct post from DB fallback, got ID %d", got.ID)
	}
	// 降级路径不写缓存（避免循环），sets 应保持 0
	if cache.sets != 0 {
		t.Errorf("expected 0 cache set after fallback (no rewrite), got %d", cache.sets)
	}
}

func TestPostService_GetPublishedBySlug_CacheErrorFallback(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	// 模拟缓存系统错误（非 miss），应降级查 DB
	cache.getErr = errors.New("redis cluster down")
	svc := newPostServiceForTest(repo, cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	got, err := svc.GetPublishedBySlug(context.Background(), post.Slug)
	if err != nil {
		t.Fatalf("should fall back to DB on cache system error, got error: %v", err)
	}
	if got.ID != post.ID {
		t.Errorf("should return correct post from DB fallback, got ID %d", got.ID)
	}
}

func TestPostService_GetPublishedBySlug_RepoError(t *testing.T) {
	repo := newMockPostRepository()
	repo.getBySlugErr = errors.New("db down")
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.GetPublishedBySlug(context.Background(), "some-slug")
	if err == nil {
		t.Fatal("expected error when repo.GetBySlug fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped getBySlugErr, got %v", err)
	}
}

// --- ListAll 测试（原 0% 覆盖） ---

func TestPostService_ListAll(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	// 创建 3 篇：2 已发布 + 1 草稿
	svc.Create(context.Background(), CreatePostInput{Title: "P1", ContentMarkdown: "c", Status: "published"})
	svc.Create(context.Background(), CreatePostInput{Title: "P2", ContentMarkdown: "c", Status: "draft"})
	svc.Create(context.Background(), CreatePostInput{Title: "P3", ContentMarkdown: "c", Status: "published"})

	// status="" 返回全部
	posts, total, err := svc.ListAll(context.Background(), 0, 10, "", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 3 {
		t.Errorf("expected total=3 for empty status, got %d", total)
	}
	if len(posts) != 3 {
		t.Errorf("expected 3 posts, got %d", len(posts))
	}

	// status="draft" 只返回草稿
	drafts, draftTotal, err := svc.ListAll(context.Background(), 0, 10, "draft", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if draftTotal != 1 {
		t.Errorf("expected draft total=1, got %d", draftTotal)
	}
	if len(drafts) != 1 {
		t.Errorf("expected 1 draft, got %d", len(drafts))
	}
	if len(drafts) > 0 && drafts[0].Status != "draft" {
		t.Errorf("expected draft status, got %s", drafts[0].Status)
	}

	// status="published" 只返回已发布
	_, pubTotal, err := svc.ListAll(context.Background(), 0, 10, "published", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pubTotal != 2 {
		t.Errorf("expected published total=2, got %d", pubTotal)
	}
}

func TestPostService_ListAll_Pagination(t *testing.T) {
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	for i := 0; i < 5; i++ {
		svc.Create(context.Background(), CreatePostInput{
			Title:           "Post",
			ContentMarkdown: "c",
			Status:          "published",
		})
	}

	// page_size=2 取前 2 条，total 仍为 5
	posts, total, err := svc.ListAll(context.Background(), 0, 2, "", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 5 {
		t.Errorf("expected total=5, got %d", total)
	}
	if len(posts) != 2 {
		t.Errorf("expected 2 posts on page, got %d", len(posts))
	}

	// offset 超出范围返回空
	empty, _, err := svc.ListAll(context.Background(), 100, 10, "", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("expected empty result for out-of-range offset, got %d", len(empty))
	}
}

func TestPostService_ListAll_RepoError(t *testing.T) {
	repo := newMockPostRepository()
	repo.listAllErr = errors.New("db down")
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, _, err := svc.ListAll(context.Background(), 0, 10, "", "", "")
	if err == nil {
		t.Fatal("expected error when repo.ListAll fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped listAllErr, got %v", err)
	}
}

func TestPostService_ListPublished_RepoError(t *testing.T) {
	repo := newMockPostRepository()
	repo.listPublishedErr = errors.New("db down")
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, _, err := svc.ListPublished(context.Background(), 0, 10, "", "")
	if err == nil {
		t.Fatal("expected error when repo.ListPublished fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped listPublishedErr, got %v", err)
	}
}

// --- generateSlug 截断分支 ---

func TestGenerateSlug_Truncate(t *testing.T) {
	// 超过 200 字符的标题应被截断到 200
	long := strings.Repeat("a", 250)
	got := generateSlug(long)
	if len(got) != 200 {
		t.Errorf("expected slug length 200, got %d", len(got))
	}
}

// =============================================================================
// Archive 测试（Task 17 扩展）
// =============================================================================

func TestPostService_Archive_GroupByYear(t *testing.T) {
	// Scenario：跨 3 个年份的已发布文章，验证年份倒序 + 组内 published_at 倒序
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	t2023 := time.Date(2023, 6, 15, 10, 0, 0, 0, time.UTC)
	t2024a := time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC)
	t2024b := time.Date(2024, 8, 20, 10, 0, 0, 0, time.UTC)
	t2025 := time.Date(2025, 1, 10, 10, 0, 0, 0, time.UTC)

	posts := []*model.Post{
		{ID: 1, Slug: "p1", Title: "P1", Status: "published", PublishedAt: &t2023},
		{ID: 2, Slug: "p2", Title: "P2", Status: "published", PublishedAt: &t2024a},
		{ID: 3, Slug: "p3", Title: "P3", Status: "published", PublishedAt: &t2024b},
		{ID: 4, Slug: "p4", Title: "P4", Status: "published", PublishedAt: &t2025},
	}
	for _, p := range posts {
		repo.posts[p.ID] = p
	}

	years, err := svc.Archive(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 年份倒序：2025, 2024, 2023
	if len(years) != 3 {
		t.Fatalf("expected 3 year groups, got %d", len(years))
	}
	if years[0].Year != 2025 {
		t.Errorf("expected first year 2025, got %d", years[0].Year)
	}
	if years[1].Year != 2024 {
		t.Errorf("expected second year 2024, got %d", years[1].Year)
	}
	if years[2].Year != 2023 {
		t.Errorf("expected third year 2023, got %d", years[2].Year)
	}

	// 2024 年有 2 篇，组内 published_at 倒序（P3 在 P2 之前）
	if years[1].PostCount != 2 {
		t.Errorf("expected 2 posts in 2024, got %d", years[1].PostCount)
	}
	if len(years[1].Posts) != 2 {
		t.Fatalf("expected 2 posts in 2024 group, got %d", len(years[1].Posts))
	}
	if years[1].Posts[0].Slug != "p3" {
		t.Errorf("expected p3 first in 2024 (later published_at), got %s", years[1].Posts[0].Slug)
	}
	if years[1].Posts[1].Slug != "p2" {
		t.Errorf("expected p2 second in 2024, got %s", years[1].Posts[1].Slug)
	}
}

func TestPostService_Archive_ExcludesDrafts(t *testing.T) {
	// Scenario：草稿不应出现在归档中
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	tPublished := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	repo.posts[1] = &model.Post{ID: 1, Slug: "pub", Title: "Pub", Status: "published", PublishedAt: &tPublished}
	repo.posts[2] = &model.Post{ID: 2, Slug: "draft", Title: "Draft", Status: "draft"}

	years, err := svc.Archive(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(years) != 1 {
		t.Fatalf("expected 1 year group (only published), got %d", len(years))
	}
	if years[0].PostCount != 1 {
		t.Errorf("expected 1 post in archive, got %d", years[0].PostCount)
	}
}

func TestPostService_Archive_Empty(t *testing.T) {
	// Scenario：无已发布文章时返回空切片
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	years, err := svc.Archive(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(years) != 0 {
		t.Errorf("expected 0 year groups for empty repo, got %d", len(years))
	}
}

func TestPostService_Archive_RepoError(t *testing.T) {
	// Scenario：ListPublished 失败时返回错误
	repo := newMockPostRepository()
	repo.listPublishedErr = errors.New("db down")
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Archive(context.Background())
	if err == nil {
		t.Fatal("expected error when repo.ListPublished fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped listPublishedErr, got %v", err)
	}
}

// =============================================================================
// Related 测试（Task 17 扩展）
// =============================================================================

func TestPostService_Related_SharedTags(t *testing.T) {
	// Scenario：按共享标签数排序，score 高的排前，排除自身
	repo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := NewPostService(repo, tagRepo, newMockSiteInfoRepository(), NewMarkdownRenderer(), NewNoopCache())

	// 创建当前文章（带 tags "Go" 和 "Web"）
	current, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Current Post",
		ContentMarkdown: "content",
		Status:          "published",
		Tags:            []string{"Go", "Web"},
	})

	// 直接插入其他已发布文章（不用 svc.Create 避免 tag 同步干扰）
	now := time.Now()
	t1 := now
	t2 := now.Add(-time.Hour)
	postA := &model.Post{ID: 100, Slug: "post-a", Title: "Post A", Status: "published", PublishedAt: &t1}
	postB := &model.Post{ID: 101, Slug: "post-b", Title: "Post B", Status: "published", PublishedAt: &t2}
	postC := &model.Post{ID: 102, Slug: "post-c", Title: "Post C", Status: "published", PublishedAt: &t2}
	repo.posts[100] = postA
	repo.posts[101] = postB
	repo.posts[102] = postC

	// postA 同时有 go 和 web（score=2），postB 只有 go（score=1），postC 只有 web（score=1）
	// 当前文章也在列表中（应被排除）
	repo.tagPosts["go"] = []model.Post{*postA, *postB, *current}
	repo.tagPosts["web"] = []model.Post{*postA, *postC, *current}

	result, err := svc.Related(context.Background(), "current-post", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) == 0 {
		t.Fatal("expected non-empty result")
	}

	// postA 共享 2 个标签，应排第一
	if result[0].Slug != "post-a" {
		t.Errorf("expected post-a first (score=2), got %s", result[0].Slug)
	}

	// 不应包含自身
	for _, r := range result {
		if r.ID == current.ID {
			t.Error("result should not include the current post itself")
		}
	}
}

func TestPostService_Related_NoTagsFallbackToRecent(t *testing.T) {
	// Scenario：当前文章无标签时，回退到最近发布的 N 篇（排除自身）
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	// 创建当前文章（无 tags）
	current, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Current",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 直接插入 3 篇更早发布的文章
	t1 := time.Now().Add(-1 * time.Hour)
	t2 := time.Now().Add(-2 * time.Hour)
	t3 := time.Now().Add(-3 * time.Hour)
	repo.posts[100] = &model.Post{ID: 100, Slug: "r1", Title: "R1", Status: "published", PublishedAt: &t1}
	repo.posts[101] = &model.Post{ID: 101, Slug: "r2", Title: "R2", Status: "published", PublishedAt: &t2}
	repo.posts[102] = &model.Post{ID: 102, Slug: "r3", Title: "R3", Status: "published", PublishedAt: &t3}

	result, err := svc.Related(context.Background(), "current", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 3 {
		t.Fatalf("expected 3 related posts, got %d", len(result))
	}

	// 应按 published_at 倒序：r1, r2, r3
	if result[0].Slug != "r1" {
		t.Errorf("expected r1 first (most recent), got %s", result[0].Slug)
	}
	if result[1].Slug != "r2" {
		t.Errorf("expected r2 second, got %s", result[1].Slug)
	}
	if result[2].Slug != "r3" {
		t.Errorf("expected r3 third, got %s", result[2].Slug)
	}

	// 不应包含自身
	for _, r := range result {
		if r.ID == current.ID {
			t.Error("result should not include the current post itself")
		}
	}
}

func TestPostService_Related_NotFound(t *testing.T) {
	// Scenario：slug 不存在时返回 ErrNotFound
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	_, err := svc.Related(context.Background(), "nonexistent", 5)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_Related_DraftReturnsNotFound(t *testing.T) {
	// Scenario：草稿文章不应有相关推荐（status != published → ErrNotFound）
	repo := newMockPostRepository()
	svc := newPostServiceForTest(repo, NewNoopCache())

	svc.Create(context.Background(), CreatePostInput{
		Title:           "Draft",
		ContentMarkdown: "content",
		Status:          "draft",
	})

	_, err := svc.Related(context.Background(), "draft", 5)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound for draft post, got %v", err)
	}
}
