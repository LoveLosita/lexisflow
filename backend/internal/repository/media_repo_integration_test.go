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

// newMediaRepoDB 为每个测试用例启动一个全新的 MySQL 容器，应用 000001 + 000003 schema
// 并返回 *gorm.DB。每用例独立容器，确保测试间数据完全隔离。
//
// 注：000003 同时创建 media / links / site_info 三张表并初始化一条 site_info 记录，
// 与 media 测试无冲突，照搬执行即可。
func newMediaRepoDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.SetupMySQL(t)
	applyMediaMigration(t, db)
	return db
}

// newMediaRepo 基于 newMediaRepoDB 构造 MediaRepository。
func newMediaRepo(t *testing.T) MediaRepository {
	t.Helper()
	return NewMediaRepository(newMediaRepoDB(t))
}

// applyMediaMigration 在已应用 000001 schema 的库上补执行 000003_media_links_siteinfo.up.sql，
// 创建 media / links / site_info 表。schema 文件路径基于本文件位置定位，不依赖运行时工作目录。
func applyMediaMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法获取当前文件路径")
	}
	schemaPath := filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations", "000003_media_links_siteinfo.up.sql")
	sqlBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("读取 media schema 文件失败 (%s): %v", schemaPath, err)
	}
	if err := db.Exec(string(sqlBytes)).Error; err != nil {
		t.Fatalf("执行 media schema 失败: %v", err)
	}
}

// makeMedia 构造一个合法的 Media 用于测试。
// uploadedAt 由调用方指定，便于排序场景控制时间顺序。
func makeMedia(filename, originalName, mimeType string, size int64, uploadedAt time.Time) *model.Media {
	return &model.Media{
		Filename:     filename,
		OriginalName: originalName,
		MimeType:     mimeType,
		Size:         size,
		URL:          "/uploads/" + filename,
		UploadedAt:   uploadedAt,
	}
}

// TestMediaRepository_Create_GetByID 验证创建媒体后能按 ID 查到，字段一致。
func TestMediaRepository_Create_GetByID(t *testing.T) {
	repo := newMediaRepo(t)
	ctx := context.Background()

	now := time.Now()
	m := makeMedia("a-uuid.png", "头像.png", "image/png", 1024, now)
	if err := repo.Create(ctx, m); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}
	if m.ID == 0 {
		t.Error("Create 后 ID 应被填充")
	}

	got, err := repo.GetByID(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetByID 失败: %v", err)
	}
	if got == nil {
		t.Fatal("GetByID 返回 nil")
	}
	if got.ID != m.ID {
		t.Errorf("ID = %d, want %d", got.ID, m.ID)
	}
	if got.Filename != "a-uuid.png" {
		t.Errorf("Filename = %q, want a-uuid.png", got.Filename)
	}
	if got.OriginalName != "头像.png" {
		t.Errorf("OriginalName = %q, want 头像.png", got.OriginalName)
	}
	if got.MimeType != "image/png" {
		t.Errorf("MimeType = %q, want image/png", got.MimeType)
	}
	if got.Size != 1024 {
		t.Errorf("Size = %d, want 1024", got.Size)
	}
	if got.URL != "/uploads/a-uuid.png" {
		t.Errorf("URL = %q, want /uploads/a-uuid.png", got.URL)
	}
}

// TestMediaRepository_GetByID_NotFound 验证查询不存在的 ID 返回 (nil, nil)。
func TestMediaRepository_GetByID_NotFound(t *testing.T) {
	repo := newMediaRepo(t)
	ctx := context.Background()

	got, err := repo.GetByID(ctx, 999999)
	if err != nil {
		t.Fatalf("查询不存在的 ID 应返回 nil error, got: %v", err)
	}
	if got != nil {
		t.Errorf("查询不存在的 ID 应返回 nil media, got: %+v", got)
	}
}

// TestMediaRepository_List_Query 验证 q 按 original_name 模糊搜索。
func TestMediaRepository_List_Query(t *testing.T) {
	repo := newMediaRepo(t)
	ctx := context.Background()

	now := time.Now()
	medias := []*model.Media{
		makeMedia("f1.png", "avatar.png", "image/png", 100, now),
		makeMedia("f2.jpg", "banner.jpg", "image/jpeg", 200, now),
		makeMedia("f3.pdf", "doc.pdf", "application/pdf", 300, now),
	}
	for _, m := range medias {
		if err := repo.Create(ctx, m); err != nil {
			t.Fatalf("Create %s 失败: %v", m.Filename, err)
		}
	}

	// q="av" 仅匹配 avatar.png
	got, total, err := repo.List(ctx, MediaListParams{Query: "av", Limit: 10})
	if err != nil {
		t.Fatalf("List q=av 失败: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if got[0].OriginalName != "avatar.png" {
		t.Errorf("got[0].OriginalName = %q, want avatar.png", got[0].OriginalName)
	}

	// q=".pdf" 仅匹配 doc.pdf
	got, total, err = repo.List(ctx, MediaListParams{Query: ".pdf", Limit: 10})
	if err != nil {
		t.Fatalf("List q=.pdf 失败: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if got[0].OriginalName != "doc.pdf" {
		t.Errorf("got[0].OriginalName = %q, want doc.pdf", got[0].OriginalName)
	}

	// q="" 不过滤，返回全部 3 条
	got, total, err = repo.List(ctx, MediaListParams{Limit: 10})
	if err != nil {
		t.Fatalf("List q=空 失败: %v", err)
	}
	if total != 3 {
		t.Errorf("total = %d, want 3", total)
	}
	if len(got) != 3 {
		t.Errorf("len = %d, want 3", len(got))
	}
}

// TestMediaRepository_List_MimeTypePrefix 验证按 mime_type 前缀筛选。
func TestMediaRepository_List_MimeTypePrefix(t *testing.T) {
	repo := newMediaRepo(t)
	ctx := context.Background()

	now := time.Now()
	medias := []*model.Media{
		makeMedia("f1.png", "a.png", "image/png", 100, now),
		makeMedia("f2.jpg", "b.jpg", "image/jpeg", 200, now),
		makeMedia("f3.pdf", "c.pdf", "application/pdf", 300, now),
		makeMedia("f4.mp4", "d.mp4", "video/mp4", 400, now),
	}
	for _, m := range medias {
		if err := repo.Create(ctx, m); err != nil {
			t.Fatalf("Create %s 失败: %v", m.Filename, err)
		}
	}

	// prefix="image/" 返回 png + jpg
	got, total, err := repo.List(ctx, MediaListParams{MimeTypePrefix: "image/", Limit: 10})
	if err != nil {
		t.Fatalf("List image/ 失败: %v", err)
	}
	if total != 2 {
		t.Errorf("image/ total = %d, want 2", total)
	}
	if len(got) != 2 {
		t.Fatalf("image/ len = %d, want 2", len(got))
	}
	for _, m := range got {
		if m.MimeType[:6] != "image/" {
			t.Errorf("MimeType = %q, 应以 image/ 开头", m.MimeType)
		}
	}

	// prefix="video/" 返回 mp4
	got, total, err = repo.List(ctx, MediaListParams{MimeTypePrefix: "video/", Limit: 10})
	if err != nil {
		t.Fatalf("List video/ 失败: %v", err)
	}
	if total != 1 {
		t.Errorf("video/ total = %d, want 1", total)
	}
	if len(got) != 1 {
		t.Fatalf("video/ len = %d, want 1", len(got))
	}
	if got[0].MimeType != "video/mp4" {
		t.Errorf("got[0].MimeType = %q, want video/mp4", got[0].MimeType)
	}
}

// TestMediaRepository_List_Sort 验证 sort=latest / name / size 三种排序。
func TestMediaRepository_List_Sort(t *testing.T) {
	repo := newMediaRepo(t)
	ctx := context.Background()

	base := time.Now()
	// 三条媒体，uploadedAt / original_name / size 各不相同
	medias := []*model.Media{
		makeMedia("old.mp4", "Old Video", "video/mp4", 500, base.Add(1*time.Second)),  // 最早、最大、首字母 O
		makeMedia("mid.png", "Mid Image", "image/png", 300, base.Add(2*time.Second)), // 中间
		makeMedia("new.pdf", "A Doc", "application/pdf", 100, base.Add(3*time.Second)), // 最新、最小、首字母 A
	}
	for _, m := range medias {
		if err := repo.Create(ctx, m); err != nil {
			t.Fatalf("Create %s 失败: %v", m.Filename, err)
		}
	}

	// sort=latest（默认）：uploaded_at DESC，最新（new.pdf）在前
	got, _, err := repo.List(ctx, MediaListParams{Sort: "latest", Limit: 10})
	if err != nil {
		t.Fatalf("List latest 失败: %v", err)
	}
	if got[0].Filename != "new.pdf" {
		t.Errorf("latest got[0].Filename = %q, want new.pdf", got[0].Filename)
	}
	if got[2].Filename != "old.mp4" {
		t.Errorf("latest got[2].Filename = %q, want old.mp4", got[2].Filename)
	}

	// sort=name：original_name ASC，"A Doc" 在前
	got, _, err = repo.List(ctx, MediaListParams{Sort: "name", Limit: 10})
	if err != nil {
		t.Fatalf("List name 失败: %v", err)
	}
	if got[0].OriginalName != "A Doc" {
		t.Errorf("name got[0].OriginalName = %q, want A Doc", got[0].OriginalName)
	}
	if got[1].OriginalName != "Mid Image" {
		t.Errorf("name got[1].OriginalName = %q, want Mid Image", got[1].OriginalName)
	}
	if got[2].OriginalName != "Old Video" {
		t.Errorf("name got[2].OriginalName = %q, want Old Video", got[2].OriginalName)
	}

	// sort=size：size DESC，500 在前
	got, _, err = repo.List(ctx, MediaListParams{Sort: "size", Limit: 10})
	if err != nil {
		t.Fatalf("List size 失败: %v", err)
	}
	if got[0].Size != 500 {
		t.Errorf("size got[0].Size = %d, want 500", got[0].Size)
	}
	if got[1].Size != 300 {
		t.Errorf("size got[1].Size = %d, want 300", got[1].Size)
	}
	if got[2].Size != 100 {
		t.Errorf("size got[2].Size = %d, want 100", got[2].Size)
	}

	// sort 为空：默认按 latest
	got, _, err = repo.List(ctx, MediaListParams{Limit: 10})
	if err != nil {
		t.Fatalf("List 空排序 失败: %v", err)
	}
	if got[0].Filename != "new.pdf" {
		t.Errorf("空排序（默认 latest）got[0].Filename = %q, want new.pdf", got[0].Filename)
	}
}

// TestMediaRepository_List_Pagination 验证分页：total 不随 offset/limit 变化、切片正确。
func TestMediaRepository_List_Pagination(t *testing.T) {
	repo := newMediaRepo(t)
	ctx := context.Background()

	base := time.Now()
	// 5 条数据，按 uploaded_at 递增
	for i := 0; i < 5; i++ {
		m := makeMedia(
			"file"+string(rune('0'+i))+".png",
			"name"+string(rune('0'+i))+".png",
			"image/png",
			int64(100+i*10),
			base.Add(time.Duration(i+1)*time.Second),
		)
		if err := repo.Create(ctx, m); err != nil {
			t.Fatalf("Create %s 失败: %v", m.Filename, err)
		}
	}

	// 第一页：limit=2，total 应为 5
	got, total, err := repo.List(ctx, MediaListParams{Sort: "latest", Offset: 0, Limit: 2})
	if err != nil {
		t.Fatalf("List 第一页失败: %v", err)
	}
	if total != 5 {
		t.Errorf("第一页 total = %d, want 5", total)
	}
	if len(got) != 2 {
		t.Errorf("第一页 len = %d, want 2", len(got))
	}
	// latest 排序：最新（i=4）在前
	if got[0].Filename != "file4.png" {
		t.Errorf("第一页 got[0].Filename = %q, want file4.png", got[0].Filename)
	}
	if got[1].Filename != "file3.png" {
		t.Errorf("第一页 got[1].Filename = %q, want file3.png", got[1].Filename)
	}

	// 第二页：offset=2，limit=2
	got, _, err = repo.List(ctx, MediaListParams{Sort: "latest", Offset: 2, Limit: 2})
	if err != nil {
		t.Fatalf("List 第二页失败: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("第二页 len = %d, want 2", len(got))
	}
	if got[0].Filename != "file2.png" {
		t.Errorf("第二页 got[0].Filename = %q, want file2.png", got[0].Filename)
	}
	if got[1].Filename != "file1.png" {
		t.Errorf("第二页 got[1].Filename = %q, want file1.png", got[1].Filename)
	}

	// 第三页：offset=4，limit=2，应只返回 1 条
	got, _, err = repo.List(ctx, MediaListParams{Sort: "latest", Offset: 4, Limit: 2})
	if err != nil {
		t.Fatalf("List 第三页失败: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("第三页 len = %d, want 1", len(got))
	}
	if got[0].Filename != "file0.png" {
		t.Errorf("第三页 got[0].Filename = %q, want file0.png", got[0].Filename)
	}

	// 第四页：offset=6，超出范围，应空
	got, total, err = repo.List(ctx, MediaListParams{Sort: "latest", Offset: 6, Limit: 2})
	if err != nil {
		t.Fatalf("List 第四页失败: %v", err)
	}
	if total != 5 {
		t.Errorf("第四页 total = %d, want 5（total 不随 offset 变化）", total)
	}
	if len(got) != 0 {
		t.Errorf("第四页 len = %d, want 0", len(got))
	}
}

// TestMediaRepository_Delete 验证删除后查询返回 (nil, nil)。
func TestMediaRepository_Delete(t *testing.T) {
	repo := newMediaRepo(t)
	ctx := context.Background()

	now := time.Now()
	m := makeMedia("to-delete.png", "删除我.png", "image/png", 256, now)
	if err := repo.Create(ctx, m); err != nil {
		t.Fatalf("Create 失败: %v", err)
	}

	if err := repo.Delete(ctx, m.ID); err != nil {
		t.Fatalf("Delete 失败: %v", err)
	}

	got, err := repo.GetByID(ctx, m.ID)
	if err != nil {
		t.Fatalf("Delete 后 GetByID 应返回 nil error, got: %v", err)
	}
	if got != nil {
		t.Errorf("Delete 后 GetByID 应返回 nil media, got: %+v", got)
	}

	// 列表查询 total 也应不再包含该记录
	_, total, err := repo.List(ctx, MediaListParams{Limit: 10})
	if err != nil {
		t.Fatalf("Delete 后 List 失败: %v", err)
	}
	if total != 0 {
		t.Errorf("Delete 后 total = %d, want 0", total)
	}
}
