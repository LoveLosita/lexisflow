package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LoveLosita/lexisflow/internal/model"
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

	// 方法级错误（优先于全局 err，为零值时不生效）
	createErr        error
	updateErr        error
	deleteErr        error
	getByIDErr       error
	getBySlugErr     error
	listPublishedErr error
	listAllErr       error
	existsBySlugErr  error

	// existsAlwaysTrue 为 true 时 ExistsBySlug 永远返回 true（除非 excludeID 匹配），
	// 用于触发 resolveSlug 自动生成 slug 时的重试上限分支。
	existsAlwaysTrue bool
}

func newMockPostRepository() *mockPostRepository {
	return &mockPostRepository{
		posts:  make(map[uint64]*model.Post),
		slugs:  make(map[string]*model.Post),
		nextID: 1,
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

// =============================================================================
// 测试用例
// =============================================================================

func TestPostService_CreateDraft(t *testing.T) {
	repo := newMockPostRepository()
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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

	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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

	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	_, err := svc.Update(context.Background(), 999, UpdatePostInput{
		Status: "published",
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_UpdateToPublished(t *testing.T) {
	repo := newMockPostRepository()
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	err := svc.Delete(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_GetPublishedBySlug_DraftReturnsNotFound(t *testing.T) {
	repo := newMockPostRepository()
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	_, err := svc.GetPublishedBySlug(context.Background(), "nonexistent")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_GetPublishedBySlug_CacheMiss(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := NewPostService(repo, NewMarkdownRenderer(), cache)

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
	svc := NewPostService(repo, NewMarkdownRenderer(), cache)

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
	svc := NewPostService(repo, NewMarkdownRenderer(), cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 预热缓存
	svc.GetPublishedBySlug(context.Background(), post.Slug)
	// Create 也会失效一次缓存（任务要求），记录基准值后检查增量
	delsBefore := cache.dels

	// 更新应失效缓存
	_, err := svc.Update(context.Background(), post.ID, UpdatePostInput{
		Title: "Updated Title",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cache.dels != delsBefore+1 {
		t.Errorf("expected %d dels after update, got %d", delsBefore+1, cache.dels)
	}
}

func TestPostService_DeleteInvalidatesCache(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	svc := NewPostService(repo, NewMarkdownRenderer(), cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 预热缓存
	svc.GetPublishedBySlug(context.Background(), post.Slug)
	delsBefore := cache.dels

	// 删除应失效缓存
	if err := svc.Delete(context.Background(), post.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cache.dels != delsBefore+1 {
		t.Errorf("expected %d dels after delete, got %d", delsBefore+1, cache.dels)
	}
}

func TestPostService_ListPublished(t *testing.T) {
	repo := newMockPostRepository()
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	// 创建 3 篇：2 篇已发布 + 1 篇草稿
	svc.Create(context.Background(), CreatePostInput{Title: "P1", ContentMarkdown: "c", Status: "published"})
	svc.Create(context.Background(), CreatePostInput{Title: "P2", ContentMarkdown: "c", Status: "published"})
	svc.Create(context.Background(), CreatePostInput{Title: "D1", ContentMarkdown: "c", Status: "draft"})

	posts, total, err := svc.ListPublished(context.Background(), 0, 10)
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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), cache)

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
	// 应失效旧 slug 缓存
	if cache.dels == 0 {
		t.Error("update with slug change should invalidate old slug cache")
	}
	// 旧 slug 不应再可查
	if _, ok := repo.slugs[oldSlug]; ok {
		t.Error("old slug should be released in repo index")
	}
}

func TestPostService_UpdateSummaryOverwrite(t *testing.T) {
	repo := newMockPostRepository()
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	_, err := svc.GetByID(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestPostService_GetByID_RepoError(t *testing.T) {
	repo := newMockPostRepository()
	repo.getByIDErr = errors.New("db down")
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), cache)

	post, _ := svc.Create(context.Background(), CreatePostInput{
		Title:           "Published",
		ContentMarkdown: "content",
		Status:          "published",
	})

	// 注入损坏的缓存值（无效 JSON），应触发反序列化失败 → 降级查 DB
	cache.data[cacheKey(post.Slug)] = "not-valid-json"

	got, err := svc.GetPublishedBySlug(context.Background(), post.Slug)
	if err != nil {
		t.Fatalf("should fall back to DB on corrupt cache, got error: %v", err)
	}
	if got.ID != post.ID {
		t.Errorf("should return correct post from DB fallback, got ID %d", got.ID)
	}
	// 降级后会重新写缓存（覆盖损坏值）
	if cache.sets != 1 {
		t.Errorf("expected 1 cache set after fallback (rewrite), got %d", cache.sets)
	}
}

func TestPostService_GetPublishedBySlug_CacheErrorFallback(t *testing.T) {
	repo := newMockPostRepository()
	cache := newMockCache()
	// 模拟缓存系统错误（非 miss），应降级查 DB
	cache.getErr = errors.New("redis cluster down")
	svc := NewPostService(repo, NewMarkdownRenderer(), cache)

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	// 创建 3 篇：2 已发布 + 1 草稿
	svc.Create(context.Background(), CreatePostInput{Title: "P1", ContentMarkdown: "c", Status: "published"})
	svc.Create(context.Background(), CreatePostInput{Title: "P2", ContentMarkdown: "c", Status: "draft"})
	svc.Create(context.Background(), CreatePostInput{Title: "P3", ContentMarkdown: "c", Status: "published"})

	// status="" 返回全部
	posts, total, err := svc.ListAll(context.Background(), 0, 10, "")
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
	drafts, draftTotal, err := svc.ListAll(context.Background(), 0, 10, "draft")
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
	_, pubTotal, err := svc.ListAll(context.Background(), 0, 10, "published")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pubTotal != 2 {
		t.Errorf("expected published total=2, got %d", pubTotal)
	}
}

func TestPostService_ListAll_Pagination(t *testing.T) {
	repo := newMockPostRepository()
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	for i := 0; i < 5; i++ {
		svc.Create(context.Background(), CreatePostInput{
			Title:           "Post",
			ContentMarkdown: "c",
			Status:          "published",
		})
	}

	// page_size=2 取前 2 条，total 仍为 5
	posts, total, err := svc.ListAll(context.Background(), 0, 2, "")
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
	empty, _, err := svc.ListAll(context.Background(), 100, 10, "")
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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	_, _, err := svc.ListAll(context.Background(), 0, 10, "")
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
	svc := NewPostService(repo, NewMarkdownRenderer(), NewNoopCache())

	_, _, err := svc.ListPublished(context.Background(), 0, 10)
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
