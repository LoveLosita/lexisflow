package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// =============================================================================
// SearchService 单元测试
//
// 复用 post_service_test.go 中的 mockPostRepository / mockTagRepository / mockCache，
// 不重复定义 mock（遵循 DRY，同一 package 内共享）。
// 缓存依赖统一用 NewNoopCache() + NewCacheLoader(NewNoopCache()) 规避 Redis。
// =============================================================================

// newSearchServiceForTest 用统一的 mock 依赖构造 SearchService，减少测试重复代码。
func newSearchServiceForTest(postRepo *mockPostRepository, tagRepo *mockTagRepository, cache Cache) SearchService {
	return NewSearchService(postRepo, tagRepo, cache, NewCacheLoader(cache))
}

// --- Search 测试 ---

func TestSearchService_Search_Success(t *testing.T) {
	// Scenario：关键字匹配 title + content_markdown，返回带高亮的结果
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	now := time.Now()
	// title 匹配的已发布文章
	postRepo.posts[1] = &model.Post{
		ID: 1, Slug: "go-tutorial", Title: "Go Tutorial Guide",
		ContentMarkdown: "learn go basics", Status: "published", PublishedAt: &now,
	}
	// content 匹配的已发布文章
	postRepo.posts[2] = &model.Post{
		ID: 2, Slug: "intro", Title: "Introduction",
		ContentMarkdown: "this is a go language intro", Status: "published", PublishedAt: &now,
	}
	// 草稿（不应被搜到）
	postRepo.posts[3] = &model.Post{
		ID: 3, Slug: "draft", Title: "Go Draft",
		ContentMarkdown: "go go go", Status: "draft", PublishedAt: &now,
	}

	resp, err := svc.Search(context.Background(), "go", 1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Pagination.Total != 2 {
		t.Errorf("expected total 2 (only published), got %d", resp.Pagination.Total)
	}
	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 results, got %d", len(resp.Data))
	}

	// 验证高亮：title 或 summary 中应包含 <em>go</em>
	for _, item := range resp.Data {
		if !strings.Contains(strings.ToLower(item.Title), "<em>go</em>") &&
			!strings.Contains(strings.ToLower(item.Summary), "<em>go</em>") {
			t.Errorf("expected highlight <em>go</em> in title or summary, got title=%q summary=%q",
				item.Title, item.Summary)
		}
	}
}

func TestSearchService_Search_EmptyQuery(t *testing.T) {
	// Scenario：空关键字返回 ErrInvalidInput
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	_, err := svc.Search(context.Background(), "", 1, 10)
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for empty query, got %v", err)
	}
}

func TestSearchService_Search_DefaultPagination(t *testing.T) {
	// Scenario：page/pageSize < 1 时用默认值（page=1, pageSize=20）
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	now := time.Now()
	postRepo.posts[1] = &model.Post{
		ID: 1, Slug: "p1", Title: "Go", ContentMarkdown: "x",
		Status: "published", PublishedAt: &now,
	}

	resp, err := svc.Search(context.Background(), "go", 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Pagination.Page != 1 {
		t.Errorf("expected default page 1, got %d", resp.Pagination.Page)
	}
	if resp.Pagination.PageSize != 20 {
		t.Errorf("expected default page_size 20, got %d", resp.Pagination.PageSize)
	}
}

func TestSearchService_Search_Pagination(t *testing.T) {
	// Scenario：分页返回，total 为全部匹配数
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	now := time.Now()
	for i := 1; i <= 5; i++ {
		postRepo.posts[uint64(i)] = &model.Post{
			ID: uint64(i), Slug: "go-" + string(rune('a'+i-1)), Title: "Go " + string(rune('a'+i-1)),
			ContentMarkdown: "x", Status: "published", PublishedAt: &now,
		}
	}

	// page_size=2 取前 2 条，total 仍为 5
	resp, err := svc.Search(context.Background(), "go", 1, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Pagination.Total != 5 {
		t.Errorf("expected total 5, got %d", resp.Pagination.Total)
	}
	if len(resp.Data) != 2 {
		t.Errorf("expected 2 results on page, got %d", len(resp.Data))
	}

	// page=3 超出范围返回空
	resp2, err := svc.Search(context.Background(), "go", 3, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp2.Data) != 1 {
		t.Errorf("expected 1 result on page 3 (5 items, page_size 2), got %d", len(resp2.Data))
	}
}

func TestSearchService_Search_RepoError(t *testing.T) {
	// Scenario：SearchPublished 失败时返回错误
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	postRepo.searchPublishedErr = errors.New("db down")
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	_, err := svc.Search(context.Background(), "go", 1, 10)
	if err == nil {
		t.Fatal("expected error when SearchPublished fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped searchPublishedErr, got %v", err)
	}
}

func TestSearchService_Search_TagsAttached(t *testing.T) {
	// Scenario：每条搜索结果应附带该文章的 tags
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	now := time.Now()
	postRepo.posts[1] = &model.Post{
		ID: 1, Slug: "go-tutorial", Title: "Go Tutorial",
		ContentMarkdown: "learn go", Status: "published", PublishedAt: &now,
	}

	// 为该文章关联 2 个 tag
	tag := &model.Tag{Name: "Go", Slug: "go"}
	tagRepo.Create(context.Background(), tag)
	tag2 := &model.Tag{Name: "Web", Slug: "web"}
	tagRepo.Create(context.Background(), tag2)
	tagRepo.postTags[1] = []model.Tag{*tag, *tag2}

	resp, err := svc.Search(context.Background(), "go", 1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Data) != 1 {
		t.Fatalf("expected 1 result, got %d", len(resp.Data))
	}
	if len(resp.Data[0].Tags) != 2 {
		t.Errorf("expected 2 tags attached, got %d", len(resp.Data[0].Tags))
	}
}

func TestSearchService_Search_NoMatch(t *testing.T) {
	// Scenario：无匹配时返回空数据 + total 0
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	now := time.Now()
	postRepo.posts[1] = &model.Post{
		ID: 1, Slug: "p1", Title: "Rust", ContentMarkdown: "rust lang",
		Status: "published", PublishedAt: &now,
	}

	resp, err := svc.Search(context.Background(), "go", 1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Pagination.Total != 0 {
		t.Errorf("expected total 0, got %d", resp.Pagination.Total)
	}
	if len(resp.Data) != 0 {
		t.Errorf("expected 0 results, got %d", len(resp.Data))
	}
}

// --- PopularTerms 测试 ---

func TestSearchService_PopularTerms_Success(t *testing.T) {
	// Scenario：返回前 8 个标签名（按 tag id 升序）
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	// 创建 10 个标签，应只返回前 8 个
	for i := 0; i < 10; i++ {
		name := "tag" + string(rune('0'+i))
		tagRepo.Create(context.Background(), &model.Tag{Name: name, Slug: "slug" + string(rune('0'+i))})
	}

	terms, err := svc.PopularTerms(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(terms) != 8 {
		t.Errorf("expected 8 popular terms, got %d", len(terms))
	}
	// 第一个应为 tag0（按 id 升序，ListAll 已排序）
	if len(terms) > 0 && terms[0] != "tag0" {
		t.Errorf("expected first term tag0, got %s", terms[0])
	}
}

func TestSearchService_PopularTerms_LessThan8(t *testing.T) {
	// Scenario：标签少于 8 个时返回全部
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	for i := 0; i < 3; i++ {
		tagRepo.Create(context.Background(), &model.Tag{
			Name: "t" + string(rune('0'+i)), Slug: "s" + string(rune('0'+i)),
		})
	}

	terms, err := svc.PopularTerms(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(terms) != 3 {
		t.Errorf("expected 3 terms (less than 8), got %d", len(terms))
	}
}

func TestSearchService_PopularTerms_Empty(t *testing.T) {
	// Scenario：无标签时返回空切片
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	terms, err := svc.PopularTerms(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(terms) != 0 {
		t.Errorf("expected 0 terms for empty repo, got %d", len(terms))
	}
}

func TestSearchService_PopularTerms_RepoError(t *testing.T) {
	// Scenario：ListAll 失败时返回错误
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	tagRepo.listAllErr = errors.New("db down")
	svc := newSearchServiceForTest(postRepo, tagRepo, NewNoopCache())

	_, err := svc.PopularTerms(context.Background())
	if err == nil {
		t.Fatal("expected error when ListAll fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped listAllErr, got %v", err)
	}
}

func TestSearchService_PopularTerms_CacheHit(t *testing.T) {
	// Scenario：第二次调用应命中缓存（不查 tagRepo）
	postRepo := newMockPostRepository()
	tagRepo := newMockTagRepository()
	cache := newMockCache()
	svc := newSearchServiceForTest(postRepo, tagRepo, cache)

	tagRepo.Create(context.Background(), &model.Tag{Name: "Go", Slug: "go"})

	// 第一次：miss → 查 DB → 写缓存
	terms1, err := svc.PopularTerms(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(terms1) != 1 {
		t.Fatalf("expected 1 term, got %d", len(terms1))
	}
	setsAfterFirst := cache.sets

	// 第二次：应命中缓存
	terms2, err := svc.PopularTerms(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(terms2) != 1 || terms2[0] != "Go" {
		t.Errorf("expected same term Go from cache, got %v", terms2)
	}
	// 命中缓存不应再写
	if cache.sets != setsAfterFirst {
		t.Errorf("cache should not be written on hit, sets before=%d after=%d",
			setsAfterFirst, cache.sets)
	}
}

// --- 高亮辅助函数测试 ---

func TestHighlightAll(t *testing.T) {
	// Scenario：所有出现的关键字用 <em> 包裹，大小写不敏感，保留原大小写
	cases := []struct {
		s, q, want string
	}{
		{"Hello World", "world", "Hello <em>World</em>"},
		{"Go go GO", "go", "<em>Go</em> <em>go</em> <em>GO</em>"},
		{"no match here", "xyz", "no match here"},
		{"", "q", ""},
		{"hello", "", "hello"},
	}
	for _, c := range cases {
		got := highlightAll(c.s, c.q)
		if got != c.want {
			t.Errorf("highlightAll(%q, %q) = %q, want %q", c.s, c.q, got, c.want)
		}
	}
}

func TestBuildHighlight_TitleAndContentMatch(t *testing.T) {
	// Scenario：content_markdown 匹配时，summary 从 content 截取并高亮
	post := model.Post{
		Title:           "Go Tutorial",
		ContentMarkdown: "this is a long article about go language basics",
		Summary:         "short summary",
	}
	title, summary := buildHighlight(post, "go")
	if !strings.Contains(title, "<em>Go</em>") {
		t.Errorf("expected title highlighted, got %q", title)
	}
	// summary 应从 content 截取（含 <em>go</em>）
	if !strings.Contains(summary, "<em>go</em>") {
		t.Errorf("expected summary highlighted from content, got %q", summary)
	}
}

func TestBuildHighlight_TitleOnlyMatch(t *testing.T) {
	// Scenario：仅 title 匹配时，summary 用 post.Summary 并高亮
	post := model.Post{
		Title:           "Go Tutorial",
		ContentMarkdown: "no keyword here",
		Summary:         "a go summary",
	}
	title, summary := buildHighlight(post, "go")
	if !strings.Contains(title, "<em>Go</em>") {
		t.Errorf("expected title highlighted, got %q", title)
	}
	if !strings.Contains(summary, "<em>go</em>") {
		t.Errorf("expected summary highlighted from post.Summary, got %q", summary)
	}
}
