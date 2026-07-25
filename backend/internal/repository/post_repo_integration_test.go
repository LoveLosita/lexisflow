//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/testutil"
)

// newPostRepo 为每个测试用例启动一个全新的 MySQL 容器并构造 PostRepository。
// 每个测试用例独立容器，确保测试间数据完全隔离。
func newPostRepo(t *testing.T) PostRepository {
	t.Helper()
	db := testutil.SetupMySQL(t)
	return NewPostRepository(db)
}

// makePost 构造一个合法的 Post 用于测试。
// status 为 "published" 时自动设置 PublishedAt，否则为 nil。
func makePost(slug, title, status string) *model.Post {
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

// TestPostRepository_Create 验证创建文章后字段被正确填充。
func TestPostRepository_Create(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	post := makePost("hello-world", "Hello World", "draft")
	if err := repo.Create(ctx, post); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}

	if post.ID == 0 {
		t.Error("Create 后 ID 应被填充")
	}
	if post.Slug != "hello-world" {
		t.Errorf("Slug = %q, want hello-world", post.Slug)
	}
	if post.Title != "Hello World" {
		t.Errorf("Title = %q, want Hello World", post.Title)
	}
	if post.ContentHTML != "<h1>Hello World</h1>" {
		t.Errorf("ContentHTML = %q, want <h1>Hello World</h1>", post.ContentHTML)
	}
	if post.Status != "draft" {
		t.Errorf("Status = %q, want draft", post.Status)
	}
	if post.CreatedAt.IsZero() {
		t.Error("CreatedAt 不应为零值")
	}
	if post.UpdatedAt.IsZero() {
		t.Error("UpdatedAt 不应为零值")
	}
	if post.PublishedAt != nil {
		t.Error("draft 文章 PublishedAt 应为 nil")
	}
}

// TestPostRepository_GetByID 验证按 ID 查询返回正确文章。
func TestPostRepository_GetByID(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	post := makePost("get-by-id", "Get By ID", "published")
	if err := repo.Create(ctx, post); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}

	got, err := repo.GetByID(ctx, post.ID)
	if err != nil {
		t.Fatalf("GetByID 失败: %v", err)
	}
	if got == nil {
		t.Fatal("GetByID 返回 nil")
	}
	if got.ID != post.ID {
		t.Errorf("ID = %d, want %d", got.ID, post.ID)
	}
	if got.Slug != post.Slug {
		t.Errorf("Slug = %q, want %q", got.Slug, post.Slug)
	}
	if got.Title != post.Title {
		t.Errorf("Title = %q, want %q", got.Title, post.Title)
	}
	if got.Status != post.Status {
		t.Errorf("Status = %q, want %q", got.Status, post.Status)
	}
}

// TestPostRepository_GetBySlug 验证按 slug 查询返回正确文章。
func TestPostRepository_GetBySlug(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	post := makePost("get-by-slug", "Get By Slug", "published")
	if err := repo.Create(ctx, post); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}

	got, err := repo.GetBySlug(ctx, "get-by-slug")
	if err != nil {
		t.Fatalf("GetBySlug 失败: %v", err)
	}
	if got == nil {
		t.Fatal("GetBySlug 返回 nil")
	}
	if got.ID != post.ID {
		t.Errorf("ID = %d, want %d", got.ID, post.ID)
	}
	if got.Slug != "get-by-slug" {
		t.Errorf("Slug = %q, want get-by-slug", got.Slug)
	}
}

// TestPostRepository_GetByID_NotFound 验证查询不存在的 ID 返回 (nil, nil)。
func TestPostRepository_GetByID_NotFound(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	got, err := repo.GetByID(ctx, 999999)
	if err != nil {
		t.Fatalf("查询不存在的 ID 应返回 nil error, got: %v", err)
	}
	if got != nil {
		t.Errorf("查询不存在的 ID 应返回 nil post, got: %+v", got)
	}
}

// TestPostRepository_Update 验证更新字段后 updated_at 变化。
func TestPostRepository_Update(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	post := makePost("update-test", "Original", "draft")
	if err := repo.Create(ctx, post); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}
	oldUpdated := post.UpdatedAt

	// 等待超过 1 秒确保 MySQL DATETIME（秒级精度）能记录到差异
	time.Sleep(1100 * time.Millisecond)

	post.Title = "Updated Title"
	post.ContentMarkdown = "# Updated"
	post.ContentHTML = "<h1>Updated</h1>"
	post.Status = "published"
	pa := time.Now()
	post.PublishedAt = &pa

	if err := repo.Update(ctx, post); err != nil {
		t.Fatalf("Update 失败: %v", err)
	}

	got, err := repo.GetByID(ctx, post.ID)
	if err != nil {
		t.Fatalf("Update 后 GetByID 失败: %v", err)
	}
	if got == nil {
		t.Fatal("Update 后 GetByID 返回 nil")
	}
	if got.Title != "Updated Title" {
		t.Errorf("Title = %q, want Updated Title", got.Title)
	}
	if got.ContentHTML != "<h1>Updated</h1>" {
		t.Errorf("ContentHTML = %q, want <h1>Updated</h1>", got.ContentHTML)
	}
	if got.Status != "published" {
		t.Errorf("Status = %q, want published", got.Status)
	}
	if got.PublishedAt == nil {
		t.Error("published 文章 PublishedAt 不应为 nil")
	}
	// GORM Save 会自动更新 UpdatedAt，验证其严格大于旧值
	if !got.UpdatedAt.After(oldUpdated) {
		t.Errorf("UpdatedAt 应变大: got %v, old %v", got.UpdatedAt, oldUpdated)
	}
}

// TestPostRepository_Delete 验证删除后查询返回 (nil, nil)。
func TestPostRepository_Delete(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	post := makePost("delete-test", "Delete", "draft")
	if err := repo.Create(ctx, post); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}

	if err := repo.Delete(ctx, post.ID); err != nil {
		t.Fatalf("Delete 失败: %v", err)
	}

	got, err := repo.GetByID(ctx, post.ID)
	if err != nil {
		t.Fatalf("Delete 后 GetByID 应返回 nil error, got: %v", err)
	}
	if got != nil {
		t.Errorf("Delete 后 GetByID 应返回 nil post, got: %+v", got)
	}
}

// TestPostRepository_ListPublished 验证只返回 published、按 published_at 倒序、分页正确。
func TestPostRepository_ListPublished(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	// 创建 3 篇 published（published_at 递增）+ 1 篇 draft
	// draft 不应出现在 ListPublished 结果中
	base := time.Now()
	t1 := base.Add(1 * time.Second)
	t2 := base.Add(2 * time.Second)
	t3 := base.Add(3 * time.Second)

	posts := []*model.Post{
		{Slug: "p1", Title: "P1", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t1, CreatedAt: base, UpdatedAt: t1},
		{Slug: "p2", Title: "P2", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t2, CreatedAt: base, UpdatedAt: t2},
		{Slug: "p3", Title: "P3", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t3, CreatedAt: base, UpdatedAt: t3},
		{Slug: "d1", Title: "D1", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "draft", CreatedAt: base, UpdatedAt: t3},
	}
	for _, p := range posts {
		if err := repo.Create(ctx, p); err != nil {
			t.Fatalf("Create %s 失败: %v", p.Slug, err)
		}
	}

	// 第一页，page_size=2
	got, total, err := repo.ListPublished(ctx, 0, 2)
	if err != nil {
		t.Fatalf("ListPublished 失败: %v", err)
	}
	if total != 3 {
		t.Errorf("total = %d, want 3（draft 不计入）", total)
	}
	if len(got) != 2 {
		t.Errorf("第一页 len = %d, want 2", len(got))
	}
	// 按 published_at 倒序：t3 最新在前
	if got[0].Slug != "p3" {
		t.Errorf("got[0].Slug = %q, want p3（最新发布）", got[0].Slug)
	}
	if got[1].Slug != "p2" {
		t.Errorf("got[1].Slug = %q, want p2", got[1].Slug)
	}

	// 第二页
	got2, _, err := repo.ListPublished(ctx, 2, 2)
	if err != nil {
		t.Fatalf("ListPublished 第二页失败: %v", err)
	}
	if len(got2) != 1 {
		t.Errorf("第二页 len = %d, want 1", len(got2))
	}
	if got2[0].Slug != "p1" {
		t.Errorf("got2[0].Slug = %q, want p1（最旧发布）", got2[0].Slug)
	}

	// 第三页：超出范围应为空
	got3, _, err := repo.ListPublished(ctx, 4, 2)
	if err != nil {
		t.Fatalf("ListPublished 第三页失败: %v", err)
	}
	if len(got3) != 0 {
		t.Errorf("第三页 len = %d, want 0", len(got3))
	}
}

// TestPostRepository_ListAll 验证 status 过滤、分页、按 updated_at 倒序。
func TestPostRepository_ListAll(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	base := time.Now()
	t1 := base.Add(1 * time.Second)
	t2 := base.Add(2 * time.Second)

	// 三篇文章，updated_at 各不相同：a-pub 最旧，b-draft 与 c-pub 同时间但 c-pub 后插入
	posts := []*model.Post{
		{Slug: "a-pub", Title: "A", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t1, CreatedAt: base, UpdatedAt: t1},
		{Slug: "b-draft", Title: "B", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "draft", CreatedAt: base, UpdatedAt: t2},
		{Slug: "c-pub", Title: "C", Summary: "s", ContentMarkdown: "c", ContentHTML: "h", Status: "published", PublishedAt: &t2, CreatedAt: base, UpdatedAt: t2},
	}
	for _, p := range posts {
		if err := repo.Create(ctx, p); err != nil {
			t.Fatalf("Create %s 失败: %v", p.Slug, err)
		}
	}

	// 不过滤：3 条，按 updated_at 倒序
	got, total, err := repo.ListAll(ctx, 0, 10, "")
	if err != nil {
		t.Fatalf("ListAll 失败: %v", err)
	}
	if total != 3 {
		t.Errorf("total = %d, want 3", total)
	}
	if len(got) != 3 {
		t.Errorf("len = %d, want 3", len(got))
	}
	// t1 < t2，a-pub 的 updated_at 最旧，应在最后
	if got[2].Slug != "a-pub" {
		t.Errorf("got[2].Slug = %q, want a-pub（最旧 updated_at 在最后）", got[2].Slug)
	}

	// status=published：2 条
	gotPub, totalPub, err := repo.ListAll(ctx, 0, 10, "published")
	if err != nil {
		t.Fatalf("ListAll published 失败: %v", err)
	}
	if totalPub != 2 {
		t.Errorf("published total = %d, want 2", totalPub)
	}
	if len(gotPub) != 2 {
		t.Errorf("published len = %d, want 2", len(gotPub))
	}
	for _, p := range gotPub {
		if p.Status != "published" {
			t.Errorf("过滤 published 后 status = %q, want published", p.Status)
		}
	}

	// status=draft：1 条
	gotDraft, totalDraft, err := repo.ListAll(ctx, 0, 10, "draft")
	if err != nil {
		t.Fatalf("ListAll draft 失败: %v", err)
	}
	if totalDraft != 1 {
		t.Errorf("draft total = %d, want 1", totalDraft)
	}
	if len(gotDraft) != 1 {
		t.Errorf("draft len = %d, want 1", len(gotDraft))
	}

	// 分页：page_size=1，第一页只 1 条
	gotPage, totalPage, err := repo.ListAll(ctx, 0, 1, "")
	if err != nil {
		t.Fatalf("ListAll 分页失败: %v", err)
	}
	if totalPage != 3 {
		t.Errorf("分页 total = %d, want 3", totalPage)
	}
	if len(gotPage) != 1 {
		t.Errorf("分页 len = %d, want 1", len(gotPage))
	}
}

// TestPostRepository_ExistsBySlug 验证存在性检查与排除自身 ID 的行为。
func TestPostRepository_ExistsBySlug(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	// 不存在返回 false
	exists, err := repo.ExistsBySlug(ctx, "not-exist", 0)
	if err != nil {
		t.Fatalf("ExistsBySlug 不存在场景失败: %v", err)
	}
	if exists {
		t.Error("slug 不存在时应返回 false")
	}

	// 创建一篇文章
	post := makePost("exists-slug", "Exists", "draft")
	if err := repo.Create(ctx, post); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}

	// 存在返回 true（excludeID=0，创建场景）
	exists, err = repo.ExistsBySlug(ctx, "exists-slug", 0)
	if err != nil {
		t.Fatalf("ExistsBySlug 存在场景失败: %v", err)
	}
	if !exists {
		t.Error("slug 存在时应返回 true")
	}

	// 排除自身 ID：更新场景，应返回 false
	exists, err = repo.ExistsBySlug(ctx, "exists-slug", post.ID)
	if err != nil {
		t.Fatalf("ExistsBySlug 排除自身场景失败: %v", err)
	}
	if exists {
		t.Error("排除自身 ID 时应返回 false（更新场景）")
	}
}

// TestPostRepository_SlugUnique 验证插入重复 slug 时由 MySQL 唯一约束返回错误。
func TestPostRepository_SlugUnique(t *testing.T) {
	repo := newPostRepo(t)
	ctx := context.Background()

	p1 := makePost("dup-slug", "First", "draft")
	if err := repo.Create(ctx, p1); err != nil {
		t.Fatalf("第一次 Create 失败: %v", err)
	}

	// 同 slug 再插一篇，应因 uniq_posts_slug 约束返回错误
	p2 := makePost("dup-slug", "Second", "draft")
	err := repo.Create(ctx, p2)
	if err == nil {
		t.Fatal("重复 slug 应返回错误，实际返回 nil")
	}
}
