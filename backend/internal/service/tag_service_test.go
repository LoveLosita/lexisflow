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
// TagService 单元测试
//
// 复用 post_service_test.go 中的 mockTagRepository / mockPostRepository / mockCache，
// 不重复定义 mock（遵循 DRY，同一 package 内共享）。
// 缓存依赖统一用 NewNoopCache() + NewCacheLoader(NewNoopCache()) 规避 Redis。
// =============================================================================

// newTagServiceForTest 用统一的 mock 依赖构造 TagService，减少测试重复代码。
func newTagServiceForTest(tagRepo *mockTagRepository, postRepo *mockPostRepository, cache Cache) TagService {
	return NewTagService(tagRepo, postRepo, cache, NewCacheLoader(cache))
}

// --- ListCloud 测试 ---

func TestTagService_ListCloud_SizeGrading(t *testing.T) {
	// Scenario：按 count 分级 xs/sm/md/lg/xl（0-2/3-5/6-10/11-20/21+）
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	// 创建 5 个 tag，各自关联不同数量的 post
	cases := []struct {
		name      string
		slug      string
		postCount int
		wantSize  string
	}{
		{"xs-tag", "xs-tag", 2, "xs"},
		{"sm-tag", "sm-tag", 5, "sm"},
		{"md-tag", "md-tag", 10, "md"},
		{"lg-tag", "lg-tag", 20, "lg"},
		{"xl-tag", "xl-tag", 21, "xl"},
	}

	for _, c := range cases {
		tag := &model.Tag{Name: c.name, Slug: c.slug}
		if err := tagRepo.Create(context.Background(), tag); err != nil {
			t.Fatalf("create tag %s: %v", c.name, err)
		}
		// 为每个 tag 关联 postCount 个 post（通过 postTags 反推 count）
		for i := 0; i < c.postCount; i++ {
			postID := tag.ID*1000 + uint64(i)
			tagRepo.postTags[postID] = append(tagRepo.postTags[postID], *tag)
		}
	}

	cloud, err := svc.ListCloud(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cloud) != 5 {
		t.Fatalf("expected 5 cloud items, got %d", len(cloud))
	}

	// 按 name 查找并验证 size
	byName := make(map[string]TagCloudItem, len(cloud))
	for _, item := range cloud {
		byName[item.Name] = item
	}
	for _, c := range cases {
		item, ok := byName[c.name]
		if !ok {
			t.Errorf("tag %s missing from cloud", c.name)
			continue
		}
		if item.Size != c.wantSize {
			t.Errorf("tag %s: expected size %s (count=%d), got %s", c.name, c.wantSize, c.postCount, item.Size)
		}
		if item.Count != int64(c.postCount) {
			t.Errorf("tag %s: expected count %d, got %d", c.name, c.postCount, item.Count)
		}
	}
}

func TestTagService_ListCloud_Empty(t *testing.T) {
	// Scenario：无标签时返回空切片
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	cloud, err := svc.ListCloud(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cloud) != 0 {
		t.Errorf("expected 0 cloud items for empty repo, got %d", len(cloud))
	}
}

func TestTagService_ListCloud_RepoError(t *testing.T) {
	// Scenario：ListWithCount 失败时返回错误
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	tagRepo.listWithCountErr = errors.New("db down")
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	_, err := svc.ListCloud(context.Background())
	if err == nil {
		t.Fatal("expected error when ListWithCount fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped listWithCountErr, got %v", err)
	}
}

// --- GetBySlug 测试 ---

func TestTagService_GetBySlug_Success(t *testing.T) {
	// Scenario：返回标签详情（name/slug/count/description）
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	desc := "Go language articles"
	tag := &model.Tag{Name: "Go", Slug: "go", Description: &desc}
	tagRepo.Create(context.Background(), tag)
	// 关联 3 个 post
	for i := 0; i < 3; i++ {
		tagRepo.postTags[uint64(100+i)] = []model.Tag{*tag}
	}

	detail, err := svc.GetBySlug(context.Background(), "go")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail.Name != "Go" {
		t.Errorf("expected name Go, got %s", detail.Name)
	}
	if detail.Slug != "go" {
		t.Errorf("expected slug go, got %s", detail.Slug)
	}
	if detail.Count != 3 {
		t.Errorf("expected count 3, got %d", detail.Count)
	}
	if detail.Description == nil || *detail.Description != desc {
		t.Errorf("expected description %q, got %v", desc, detail.Description)
	}
}

func TestTagService_GetBySlug_NotFound(t *testing.T) {
	// Scenario：标签不存在返回 ErrNotFound
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	_, err := svc.GetBySlug(context.Background(), "nonexistent")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestTagService_GetBySlug_RepoError(t *testing.T) {
	// Scenario：GetBySlug 失败时返回错误
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	tagRepo.getBySlugErr = errors.New("db down")
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	_, err := svc.GetBySlug(context.Background(), "go")
	if err == nil {
		t.Fatal("expected error when GetBySlug fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped getBySlugErr, got %v", err)
	}
}

// --- ListPostsByTagSlug 测试 ---

func TestTagService_ListPostsByTagSlug_Success(t *testing.T) {
	// Scenario：返回标签下已发布文章列表，含分页
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	tag := &model.Tag{Name: "Go", Slug: "go"}
	tagRepo.Create(context.Background(), tag)

	// 在 postRepo.tagPosts 中预填充 3 篇已发布文章
	now := time.Now()
	posts := []model.Post{
		{ID: 1, Slug: "p1", Title: "P1", Status: "published", PublishedAt: &now},
		{ID: 2, Slug: "p2", Title: "P2", Status: "published", PublishedAt: &now},
		{ID: 3, Slug: "p3", Title: "P3", Status: "published", PublishedAt: &now},
	}
	postRepo.tagPosts["go"] = posts

	// 每篇文章关联该 tag
	for _, p := range posts {
		tagRepo.postTags[p.ID] = []model.Tag{*tag}
	}

	resp, err := svc.ListPostsByTagSlug(context.Background(), "go", 1, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Pagination.Total != 3 {
		t.Errorf("expected total 3, got %d", resp.Pagination.Total)
	}
	if len(resp.Data) != 3 {
		t.Fatalf("expected 3 posts, got %d", len(resp.Data))
	}
	// 每篇文章应附带 tags
	for _, item := range resp.Data {
		if len(item.Tags) != 1 {
			t.Errorf("expected 1 tag per post, got %d", len(item.Tags))
		}
		if len(item.Tags) > 0 && item.Tags[0].Slug != "go" {
			t.Errorf("expected tag slug go, got %s", item.Tags[0].Slug)
		}
	}
}

func TestTagService_ListPostsByTagSlug_TagNotFound(t *testing.T) {
	// Scenario：标签不存在返回 ErrNotFound
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	_, err := svc.ListPostsByTagSlug(context.Background(), "nonexistent", 1, 10)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestTagService_ListPostsByTagSlug_PaginationInCacheKey(t *testing.T) {
	// Scenario：不同 page/pageSize 产生不同缓存 key（分页参数拼入 key）
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	cache := newMockCache()
	svc := newTagServiceForTest(tagRepo, postRepo, cache)

	tag := &model.Tag{Name: "Go", Slug: "go"}
	tagRepo.Create(context.Background(), tag)
	now := time.Now()
	postRepo.tagPosts["go"] = []model.Post{
		{ID: 1, Slug: "p1", Title: "P1", Status: "published", PublishedAt: &now},
	}

	// 第一次调用 page=1, pageSize=10
	svc.ListPostsByTagSlug(context.Background(), "go", 1, 10)
	// 第二次调用 page=2, pageSize=10（不同 page → 不同 key）
	svc.ListPostsByTagSlug(context.Background(), "go", 2, 10)

	// 验证两个不同的 key 被写入缓存
	key1 := tagPostsKey("go", 1, 10)
	key2 := tagPostsKey("go", 2, 10)
	if _, ok := cache.data[key1]; !ok {
		t.Errorf("expected cache key %s to be set", key1)
	}
	if _, ok := cache.data[key2]; !ok {
		t.Errorf("expected cache key %s to be set", key2)
	}
	if key1 == key2 {
		t.Error("cache keys for different pagination should differ")
	}
}

// --- SyncPostTags 测试 ---

func TestTagService_SyncPostTags_Success(t *testing.T) {
	// Scenario：同步标签关联，保留交集，无引用 tag 保留记录
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	tags, err := svc.SyncPostTags(context.Background(), 1, []string{"Go", "Web"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tags) != 2 {
		t.Fatalf("expected 2 tags, got %d", len(tags))
	}
	// 每个 tag 应有 ID
	for _, tg := range tags {
		if tg.ID == 0 {
			t.Error("tag ID should be set after FindOrCreateByNames")
		}
	}
	// postTags 应被更新（SyncPostTags 调用）
	if _, ok := tagRepo.postTags[1]; !ok {
		t.Error("postTags should be updated for postID 1")
	}
}

func TestTagService_SyncPostTags_EmptyNames(t *testing.T) {
	// Scenario：空标签名数组应返回空切片
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	tags, err := svc.SyncPostTags(context.Background(), 1, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tags) != 0 {
		t.Errorf("expected 0 tags for empty names, got %d", len(tags))
	}
}

func TestTagService_SyncPostTags_FindOrCreateError(t *testing.T) {
	// Scenario：FindOrCreateByNames 失败时返回错误
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	tagRepo.findOrCreateByNamesErr = errors.New("db down")
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	_, err := svc.SyncPostTags(context.Background(), 1, []string{"Go"})
	if err == nil {
		t.Fatal("expected error when FindOrCreateByNames fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped findOrCreateByNamesErr, got %v", err)
	}
}

func TestTagService_SyncPostTags_SyncPostTagsError(t *testing.T) {
	// Scenario：SyncPostTags 失败时返回错误
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	tagRepo.syncPostTagsErr = errors.New("sync failed")
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	_, err := svc.SyncPostTags(context.Background(), 1, []string{"Go"})
	if err == nil {
		t.Fatal("expected error when SyncPostTags fails, got nil")
	}
	if !strings.Contains(err.Error(), "sync failed") {
		t.Errorf("expected wrapped syncPostTagsErr, got %v", err)
	}
}

// --- ListAllForAdmin 测试 ---

func TestTagService_ListAllForAdmin_Success(t *testing.T) {
	// Scenario：返回所有标签（管理端，不分页）
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	tagRepo.Create(context.Background(), &model.Tag{Name: "Go", Slug: "go"})
	tagRepo.Create(context.Background(), &model.Tag{Name: "Web", Slug: "web"})
	tagRepo.Create(context.Background(), &model.Tag{Name: "Rust", Slug: "rust"})

	tags, err := svc.ListAllForAdmin(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tags) != 3 {
		t.Errorf("expected 3 tags, got %d", len(tags))
	}
	// 按 ID 升序
	if tags[0].Name != "Go" {
		t.Errorf("expected first tag Go, got %s", tags[0].Name)
	}
}

func TestTagService_ListAllForAdmin_Empty(t *testing.T) {
	// Scenario：无标签时返回空切片
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	tags, err := svc.ListAllForAdmin(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tags) != 0 {
		t.Errorf("expected 0 tags for empty repo, got %d", len(tags))
	}
}

func TestTagService_ListAllForAdmin_RepoError(t *testing.T) {
	// Scenario：ListAll 失败时返回错误
	tagRepo := newMockTagRepository()
	postRepo := newMockPostRepository()
	tagRepo.listAllErr = errors.New("db down")
	svc := newTagServiceForTest(tagRepo, postRepo, NewNoopCache())

	_, err := svc.ListAllForAdmin(context.Background())
	if err == nil {
		t.Fatal("expected error when ListAll fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped listAllErr, got %v", err)
	}
}

// --- generateTagSlug 测试 ---

func TestGenerateTagSlug(t *testing.T) {
	// Scenario：英文 lowercase-hyphenated，中文 md5 hex 兜底
	cases := []struct {
		name string
		want string
	}{
		{"Distributed Systems", "distributed-systems"},
		{"Go", "go"},
		{"Hello, World!", "hello-world"},
		{"UPPER CASE", "upper-case"},
		// 纯中文：md5 hex 前 8 位
		{"你好", "7eca689f"}, // md5("你好") 前 4 字节 hex
		// 混合：中文被替换为 -，trim 后只剩英文部分
		{"Hello 你好", "hello"},
		{"Go 语言", "go"},
	}

	for _, c := range cases {
		got := generateTagSlug(c.name)
		if got != c.want {
			t.Errorf("generateTagSlug(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestGenerateTagSlug_Empty(t *testing.T) {
	// Scenario：空字符串返回 md5 hex 兜底（非空）
	got := generateTagSlug("")
	if got == "" {
		t.Error("generateTagSlug(\"\") should return md5 hex fallback, got empty")
	}
	if len(got) != 8 {
		t.Errorf("expected 8-char md5 hex for empty input, got %d chars: %s", len(got), got)
	}
}
