//go:build integration

package repository

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/testutil"
)

// newTagRepoDB 为每个测试用例启动一个全新的 MySQL 容器，应用 000001 + 000002 schema
// 并返回 *gorm.DB。每用例独立容器，确保测试间数据完全隔离。
func newTagRepoDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.SetupMySQL(t)
	applyTagsMigration(t, db)
	return db
}

// newTagRepo 基于 newTagRepoDB 构造 TagRepository。
func newTagRepo(t *testing.T) TagRepository {
	t.Helper()
	return NewTagRepository(newTagRepoDB(t))
}

// applyTagsMigration 在已应用 000001 schema 的库上补执行 000002_tags.up.sql，
// 创建 tags 与 post_tags 表。schema 文件路径基于本文件位置定位，不依赖运行时工作目录。
func applyTagsMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法获取当前文件路径")
	}
	schemaPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations", "000002_tags.up.sql")
	sqlBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("读取 tags schema 文件失败 (%s): %v", schemaPath, err)
	}
	if err := db.Exec(string(sqlBytes)).Error; err != nil {
		t.Fatalf("执行 tags schema 失败: %v", err)
	}
}

// makeTag 构造一个合法的 Tag 用于测试。
func makeTag(name, slug string) *model.Tag {
	now := time.Now()
	return &model.Tag{
		Name:      name,
		Slug:      slug,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// makePostForTag 构造一个合法的 Post 用于 tag 测试中的关联。
// status 为 "published" 时自动设置 PublishedAt，否则为 nil。
func makePostForTag(slug, title, status string) *model.Post {
	now := time.Now()
	p := &model.Post{
		Slug:            slug,
		Title:           title,
		Summary:         "summary of " + title,
		ContentMarkdown: "# " + title,
		ContentHTML:     "<h1>" + title + "</h1>",
		Status:          status,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if status == "published" {
		pa := now
		p.PublishedAt = &pa
	}
	return p
}

// TestTagRepository_Create_GetBySlug 验证创建标签后能按 slug 查到。
func TestTagRepository_Create_GetBySlug(t *testing.T) {
	repo := newTagRepo(t)
	ctx := context.Background()

	tag := makeTag("Go", "go")
	if err := repo.Create(ctx, tag); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}
	if tag.ID == 0 {
		t.Error("Create 后 ID 应被填充")
	}

	got, err := repo.GetBySlug(ctx, "go")
	if err != nil {
		t.Fatalf("GetBySlug 失败: %v", err)
	}
	if got == nil {
		t.Fatal("GetBySlug 返回 nil")
	}
	if got.ID != tag.ID {
		t.Errorf("ID = %d, want %d", got.ID, tag.ID)
	}
	if got.Name != "Go" {
		t.Errorf("Name = %q, want Go", got.Name)
	}
	if got.Slug != "go" {
		t.Errorf("Slug = %q, want go", got.Slug)
	}
}

// TestTagRepository_GetBySlug_NotFound 验证查询不存在的 slug 返回 (nil, nil)。
func TestTagRepository_GetBySlug_NotFound(t *testing.T) {
	repo := newTagRepo(t)
	ctx := context.Background()

	got, err := repo.GetBySlug(ctx, "not-exist")
	if err != nil {
		t.Fatalf("查询不存在的 slug 应返回 nil error, got: %v", err)
	}
	if got != nil {
		t.Errorf("查询不存在的 slug 应返回 nil tag, got: %+v", got)
	}
}

// TestTagRepository_ListAll 验证返回所有标签，按 id 升序。
func TestTagRepository_ListAll(t *testing.T) {
	repo := newTagRepo(t)
	ctx := context.Background()

	tags := []*model.Tag{
		makeTag("Go", "go"),
		makeTag("Rust", "rust"),
		makeTag("Web", "web"),
	}
	for _, tag := range tags {
		if err := repo.Create(ctx, tag); err != nil {
			t.Fatalf("Create %s 失败: %v", tag.Name, err)
		}
	}

	got, err := repo.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll 失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	// 按 id 升序
	if got[0].Slug != "go" {
		t.Errorf("got[0].Slug = %q, want go", got[0].Slug)
	}
	if got[1].Slug != "rust" {
		t.Errorf("got[1].Slug = %q, want rust", got[1].Slug)
	}
	if got[2].Slug != "web" {
		t.Errorf("got[2].Slug = %q, want web", got[2].Slug)
	}
}

// TestTagRepository_ListWithCount 验证返回标签云数据：仅含已发布文章的标签、count 正确。
func TestTagRepository_ListWithCount(t *testing.T) {
	db := newTagRepoDB(t)
	repo := NewTagRepository(db)
	ctx := context.Background()

	// 同一个 db 上拿 PostRepository 用于造文章数据
	postRepo := NewPostRepository(db)

	// 三篇文章：2 篇 published（时间递增）+ 1 篇 draft
	base := time.Now()
	t1 := base.Add(1 * time.Second)
	t2 := base.Add(2 * time.Second)
	posts := []*model.Post{
		{Slug: "p-pub-a", Title: "A", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t1, CreatedAt: base, UpdatedAt: t1},
		{Slug: "p-pub-b", Title: "B", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t2, CreatedAt: base, UpdatedAt: t2},
		{Slug: "p-draft", Title: "D", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "draft", CreatedAt: base, UpdatedAt: t2},
	}
	for _, p := range posts {
		if err := postRepo.Create(ctx, p); err != nil {
			t.Fatalf("Create post %s 失败: %v", p.Slug, err)
		}
	}

	// 两个标签：go 关联到 2 篇 published + 1 篇 draft；rust 仅关联 draft
	tags := []*model.Tag{
		makeTag("Go", "go"),
		makeTag("Rust", "rust"),
	}
	for _, tag := range tags {
		if err := repo.Create(ctx, tag); err != nil {
			t.Fatalf("Create tag %s 失败: %v", tag.Name, err)
		}
	}

	// go 关联 p-pub-a、p-pub-b、p-draft（已发布 2 篇）
	if err := repo.SyncPostTags(ctx, posts[0].ID, []uint64{tags[0].ID}); err != nil {
		t.Fatalf("SyncPostTags p1 失败: %v", err)
	}
	if err := repo.SyncPostTags(ctx, posts[1].ID, []uint64{tags[0].ID}); err != nil {
		t.Fatalf("SyncPostTags p2 失败: %v", err)
	}
	// rust 仅关联 draft（不计入 ListWithCount）
	if err := repo.SyncPostTags(ctx, posts[2].ID, []uint64{tags[1].ID}); err != nil {
		t.Fatalf("SyncPostTags p3 失败: %v", err)
	}

	got, err := repo.ListWithCount(ctx)
	if err != nil {
		t.Fatalf("ListWithCount 失败: %v", err)
	}
	// rust 仅关联 draft，不应出现
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1（rust 仅关联 draft 不应出现）", len(got))
	}
	if got[0].Slug != "go" {
		t.Errorf("got[0].Slug = %q, want go", got[0].Slug)
	}
	if got[0].Count != 2 {
		t.Errorf("got[0].Count = %d, want 2", got[0].Count)
	}
}

// TestTagRepository_SyncPostTags 验证同步关联：保留交集、新增差异、删除差异、空数组清空。
func TestTagRepository_SyncPostTags(t *testing.T) {
	db := newTagRepoDB(t)
	repo := NewTagRepository(db)
	ctx := context.Background()
	postRepo := NewPostRepository(db)

	// 一篇文章
	post := makePostForTag("sync-post", "Sync", "published")
	if err := postRepo.Create(ctx, post); err != nil {
		t.Fatalf("Create post 失败: %v", err)
	}

	// 三个标签
	tags := []*model.Tag{
		makeTag("A", "a"),
		makeTag("B", "b"),
		makeTag("C", "c"),
	}
	for _, tag := range tags {
		if err := repo.Create(ctx, tag); err != nil {
			t.Fatalf("Create tag %s 失败: %v", tag.Name, err)
		}
	}

	// 第一次同步：关联 [A, B]
	if err := repo.SyncPostTags(ctx, post.ID, []uint64{tags[0].ID, tags[1].ID}); err != nil {
		t.Fatalf("SyncPostTags [A,B] 失败: %v", err)
	}
	got, err := repo.ListByPostID(ctx, post.ID)
	if err != nil {
		t.Fatalf("ListByPostID 失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("第一次同步后 len = %d, want 2", len(got))
	}

	// 第二次同步：[B, C] —— 保留交集 B，新增 C，删除 A
	if err := repo.SyncPostTags(ctx, post.ID, []uint64{tags[1].ID, tags[2].ID}); err != nil {
		t.Fatalf("SyncPostTags [B,C] 失败: %v", err)
	}
	got, err = repo.ListByPostID(ctx, post.ID)
	if err != nil {
		t.Fatalf("ListByPostID 第二次失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("第二次同步后 len = %d, want 2", len(got))
	}
	slugs := map[string]bool{}
	for _, tag := range got {
		slugs[tag.Slug] = true
	}
	if !slugs["b"] {
		t.Error("交集 B 未保留")
	}
	if !slugs["c"] {
		t.Error("新增 C 未出现")
	}
	if slugs["a"] {
		t.Error("差异 A 未被删除")
	}

	// 第三次同步：空数组 —— 等同于解除所有关联
	if err := repo.SyncPostTags(ctx, post.ID, nil); err != nil {
		t.Fatalf("SyncPostTags 空数组失败: %v", err)
	}
	got, err = repo.ListByPostID(ctx, post.ID)
	if err != nil {
		t.Fatalf("ListByPostID 第三次失败: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("空数组清空后 len = %d, want 0", len(got))
	}
}

// TestTagRepository_ListByPostID 验证返回文章的所有标签，按 tag id 升序。
func TestTagRepository_ListByPostID(t *testing.T) {
	db := newTagRepoDB(t)
	repo := NewTagRepository(db)
	ctx := context.Background()
	postRepo := NewPostRepository(db)

	// 两篇文章
	p1 := makePostForTag("post-1", "P1", "published")
	p2 := makePostForTag("post-2", "P2", "published")
	if err := postRepo.Create(ctx, p1); err != nil {
		t.Fatalf("Create p1 失败: %v", err)
	}
	if err := postRepo.Create(ctx, p2); err != nil {
		t.Fatalf("Create p2 失败: %v", err)
	}

	// 三个标签
	t1 := makeTag("T1", "t1")
	t2 := makeTag("T2", "t2")
	t3 := makeTag("T3", "t3")
	for _, tag := range []*model.Tag{t1, t2, t3} {
		if err := repo.Create(ctx, tag); err != nil {
			t.Fatalf("Create tag %s 失败: %v", tag.Name, err)
		}
	}

	// p1 关联 [t1, t3]；p2 关联 [t2]
	if err := repo.SyncPostTags(ctx, p1.ID, []uint64{t1.ID, t3.ID}); err != nil {
		t.Fatalf("SyncPostTags p1 失败: %v", err)
	}
	if err := repo.SyncPostTags(ctx, p2.ID, []uint64{t2.ID}); err != nil {
		t.Fatalf("SyncPostTags p2 失败: %v", err)
	}

	// p1 应返回 [t1, t3] 按 id 升序
	got, err := repo.ListByPostID(ctx, p1.ID)
	if err != nil {
		t.Fatalf("ListByPostID p1 失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("p1 len = %d, want 2", len(got))
	}
	if got[0].Slug != "t1" {
		t.Errorf("got[0].Slug = %q, want t1", got[0].Slug)
	}
	if got[1].Slug != "t3" {
		t.Errorf("got[1].Slug = %q, want t3", got[1].Slug)
	}

	// p2 应返回 [t2]
	got2, err := repo.ListByPostID(ctx, p2.ID)
	if err != nil {
		t.Fatalf("ListByPostID p2 失败: %v", err)
	}
	if len(got2) != 1 {
		t.Fatalf("p2 len = %d, want 1", len(got2))
	}
	if got2[0].Slug != "t2" {
		t.Errorf("got2[0].Slug = %q, want t2", got2[0].Slug)
	}
}

// TestTagRepository_CountPostsByTag 验证统计标签下已发布文章数。
func TestTagRepository_CountPostsByTag(t *testing.T) {
	db := newTagRepoDB(t)
	repo := NewTagRepository(db)
	ctx := context.Background()
	postRepo := NewPostRepository(db)

	// 三篇文章：2 篇 published + 1 篇 draft
	base := time.Now()
	t1 := base.Add(1 * time.Second)
	t2 := base.Add(2 * time.Second)
	posts := []*model.Post{
		{Slug: "cp-pub-1", Title: "P1", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t1, CreatedAt: base, UpdatedAt: t1},
		{Slug: "cp-pub-2", Title: "P2", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t2, CreatedAt: base, UpdatedAt: t2},
		{Slug: "cp-draft", Title: "D", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "draft", CreatedAt: base, UpdatedAt: t2},
	}
	for _, p := range posts {
		if err := postRepo.Create(ctx, p); err != nil {
			t.Fatalf("Create post %s 失败: %v", p.Slug, err)
		}
	}

	// 一个标签关联全部三篇
	tag := makeTag("Count", "count")
	if err := repo.Create(ctx, tag); err != nil {
		t.Fatalf("Create tag 失败: %v", err)
	}
	if err := repo.SyncPostTags(ctx, posts[0].ID, []uint64{tag.ID}); err != nil {
		t.Fatalf("SyncPostTags p1 失败: %v", err)
	}
	if err := repo.SyncPostTags(ctx, posts[1].ID, []uint64{tag.ID}); err != nil {
		t.Fatalf("SyncPostTags p2 失败: %v", err)
	}
	if err := repo.SyncPostTags(ctx, posts[2].ID, []uint64{tag.ID}); err != nil {
		t.Fatalf("SyncPostTags p3 失败: %v", err)
	}

	// 已发布 2 篇
	count, err := repo.CountPostsByTag(ctx, tag.ID)
	if err != nil {
		t.Fatalf("CountPostsByTag 失败: %v", err)
	}
	if count != 2 {
		t.Errorf("count = %d, want 2（draft 不计入）", count)
	}

	// 不存在的标签返回 0
	count, err = repo.CountPostsByTag(ctx, 999999)
	if err != nil {
		t.Fatalf("CountPostsByTag 不存在场景失败: %v", err)
	}
	if count != 0 {
		t.Errorf("不存在标签 count = %d, want 0", count)
	}
}

// TestTagRepository_FindOrCreateByNames 验证已存在复用、不存在创建、顺序保持。
func TestTagRepository_FindOrCreateByNames(t *testing.T) {
	repo := newTagRepo(t)
	ctx := context.Background()

	// 预置一个已存在的标签
	existing := makeTag("Existing", "existing")
	if err := repo.Create(ctx, existing); err != nil {
		t.Fatalf("Create existing 失败: %v", err)
	}

	// 入参：existing（已存在）+ new1 + new2（待创建）
	input := []model.Tag{
		{Name: "Existing", Slug: "existing-ignored"}, // slug 应被库中现存覆盖
		{Name: "New1", Slug: "new1"},
		{Name: "New2", Slug: "new2"},
	}

	got, err := repo.FindOrCreateByNames(ctx, input)
	if err != nil {
		t.Fatalf("FindOrCreateByNames 失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}

	// existing 复用：ID 应等于预置的 existing.ID，slug 以库中为准
	if got[0].ID != existing.ID {
		t.Errorf("existing ID = %d, want %d（应复用）", got[0].ID, existing.ID)
	}
	if got[0].Slug != "existing" {
		t.Errorf("existing Slug = %q, want existing（应忽略入参 slug）", got[0].Slug)
	}

	// new1 / new2 应被创建并填充 ID
	if got[1].ID == 0 {
		t.Error("New1 应被创建并填充 ID")
	}
	if got[1].Slug != "new1" {
		t.Errorf("New1 Slug = %q, want new1", got[1].Slug)
	}
	if got[2].ID == 0 {
		t.Error("New2 应被创建并填充 ID")
	}
	if got[2].Slug != "new2" {
		t.Errorf("New2 Slug = %q, want new2", got[2].Slug)
	}

	// 顺序应与入参一致
	if got[0].Name != "Existing" || got[1].Name != "New1" || got[2].Name != "New2" {
		t.Errorf("顺序错乱: got %v", []string{got[0].Name, got[1].Name, got[2].Name})
	}

	// 再次调用：此时三个标签都应已存在，应全部复用，不应创建新记录
	got2, err := repo.FindOrCreateByNames(ctx, input)
	if err != nil {
		t.Fatalf("第二次 FindOrCreateByNames 失败: %v", err)
	}
	for i := range got {
		if got2[i].ID != got[i].ID {
			t.Errorf("第二次调用 ID 不一致：第 %d 个 got %d want %d", i, got2[i].ID, got[i].ID)
		}
	}

	// 空入参应返回 (nil, nil)
	got3, err := repo.FindOrCreateByNames(ctx, nil)
	if err != nil {
		t.Fatalf("空入参 FindOrCreateByNames 失败: %v", err)
	}
	if got3 != nil {
		t.Errorf("空入参应返回 nil, got: %+v", got3)
	}
}
