package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// =============================================================================
// MediaService 单元测试
//
// 需要单独定义 mockMediaRepository（其他 test 文件未定义），
// 遵循现有 mock 模式（map 模拟 DB + 方法级错误注入）。
// MediaService 不依赖缓存，构造只需 repo + cfg.Media.UploadPath。
// =============================================================================

// mockMediaRepository 是 MediaRepository 的内存实现，用于单元测试。
//
// 通过 map 模拟 DB 行为，错误注入策略与 mockPostRepository 一致
// （err 全局 + xxxErr 方法级，方法级优先）。
type mockMediaRepository struct {
	medias map[uint64]*model.Media // 主键索引
	nextID uint64
	err    error // 全局错误

	// 方法级错误（优先于全局 err）
	createErr  error
	getByIDErr error
	listErr    error
	deleteErr  error

	// listResult 可预填充 List 返回结果（覆盖默认从 medias 推导的行为）
	listResult  []model.Media
	listTotal   int64
	listCalled  bool
	listParams  repository.MediaListParams // 记录上次调用参数，便于断言
	createCalls int                        // 记录 Create 调用次数
}

func newMockMediaRepository() *mockMediaRepository {
	return &mockMediaRepository{
		medias: make(map[uint64]*model.Media),
		nextID: 1,
	}
}

func (m *mockMediaRepository) Create(_ context.Context, media *model.Media) error {
	m.createCalls++
	if m.createErr != nil {
		return m.createErr
	}
	if m.err != nil {
		return m.err
	}
	media.ID = m.nextID
	m.nextID++
	m.medias[media.ID] = media
	return nil
}

func (m *mockMediaRepository) GetByID(_ context.Context, id uint64) (*model.Media, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}
	if m.err != nil {
		return nil, m.err
	}
	media, ok := m.medias[id]
	if !ok {
		return nil, nil
	}
	cp := *media
	return &cp, nil
}

// List 模拟 List 行为：
//   - listResult 非 nil 时直接返回预填充结果；
//   - 否则按 MimeTypePrefix 简单过滤 medias，按 uploaded_at 倒序分页。
func (m *mockMediaRepository) List(_ context.Context, params repository.MediaListParams) ([]model.Media, int64, error) {
	m.listCalled = true
	m.listParams = params
	if m.listErr != nil {
		return nil, 0, m.listErr
	}
	if m.err != nil {
		return nil, 0, m.err
	}
	if m.listResult != nil {
		return m.listResult, m.listTotal, nil
	}

	// 从 medias 推导：按 MimeTypePrefix 过滤
	var all []model.Media
	for _, mm := range m.medias {
		if params.MimeTypePrefix != "" && !strings.HasPrefix(mm.MimeType, params.MimeTypePrefix) {
			continue
		}
		if params.Query != "" && !strings.Contains(mm.OriginalName, params.Query) {
			continue
		}
		all = append(all, *mm)
	}
	total := int64(len(all))
	// 简单分页
	if params.Offset >= len(all) {
		return []model.Media{}, total, nil
	}
	end := params.Offset + params.Limit
	if end > len(all) {
		end = len(all)
	}
	return all[params.Offset:end], total, nil
}

func (m *mockMediaRepository) Delete(_ context.Context, id uint64) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	if m.err != nil {
		return m.err
	}
	delete(m.medias, id)
	return nil
}

// --- 辅助：构造 multipart.FileHeader ---

// createFileHeader 构造一个真实的 *multipart.FileHeader，包含给定内容。
// 用 multipart.NewWriter 写入一个 part，再 ReadForm 解析出来，
// 确保 fileHeader.Open() 能读出 content。
func createFileHeader(t *testing.T, filename, mimeType string, content []byte) *multipart.FileHeader {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	h.Set("Content-Type", mimeType)
	part, err := writer.CreatePart(h)
	if err != nil {
		t.Fatalf("create part: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	reader := multipart.NewReader(body, writer.Boundary())
	form, err := reader.ReadForm(int64(len(content) + 1024))
	if err != nil {
		t.Fatalf("read form: %v", err)
	}
	files := form.File["file"]
	if len(files) != 1 {
		t.Fatalf("expected 1 file in form, got %d", len(files))
	}
	return files[0]
}

// createPNGBytes 生成一个 2x3 的 PNG 图片字节，用于测试图片宽高解析。
func createPNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 3))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// newMediaServiceForTest 用临时目录构造 MediaService，返回 service 与目录路径。
// 测试结束时自动清理临时目录。
func newMediaServiceForTest(t *testing.T, repo *mockMediaRepository) (MediaService, string) {
	t.Helper()
	uploadPath := t.TempDir()
	cfg := &config.Config{
		Media: config.MediaConfig{UploadPath: uploadPath},
	}
	return NewMediaService(repo, cfg), uploadPath
}

// --- Upload 测试 ---

func TestMediaService_Upload_Success(t *testing.T) {
	// Scenario：成功上传 PNG 图片，验证文件落盘 + DB 记录 + 返回 DTO
	repo := newMockMediaRepository()
	svc, uploadPath := newMediaServiceForTest(t, repo)

	content := createPNGBytes(t)
	fh := createFileHeader(t, "avatar.png", "image/png", content)

	item, err := svc.Upload(context.Background(), fh)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.ID == 0 {
		t.Error("expected non-zero ID after Create")
	}
	if item.MimeType != "image/png" {
		t.Errorf("expected mime_type image/png, got %s", item.MimeType)
	}
	if item.Size != int64(len(content)) {
		t.Errorf("expected size %d, got %d", len(content), item.Size)
	}
	if item.URL != fmt.Sprintf("/api/media/%d", item.ID) {
		t.Errorf("expected URL /api/media/%d, got %s", item.ID, item.URL)
	}
	// PNG 应解析出宽高
	if item.Width == nil || *item.Width != 2 {
		t.Errorf("expected width 2, got %v", item.Width)
	}
	if item.Height == nil || *item.Height != 3 {
		t.Errorf("expected height 3, got %v", item.Height)
	}

	// 验证文件落盘
	entries, err := os.ReadDir(uploadPath)
	if err != nil {
		t.Fatalf("read upload dir: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("expected 1 file in upload dir, got %d", len(entries))
	}
	if len(entries) > 0 && entries[0].Name() != item.Filename {
		t.Errorf("expected filename %s, got %s", item.Filename, entries[0].Name())
	}

	// 验证 DB 记录
	if repo.createCalls != 1 {
		t.Errorf("expected 1 Create call, got %d", repo.createCalls)
	}
	if _, ok := repo.medias[item.ID]; !ok {
		t.Error("media record should exist in repo after Upload")
	}
}

func TestMediaService_Upload_FileTooLarge(t *testing.T) {
	// Scenario：超过 10MB 返回 ErrFileTooLarge
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	// 构造一个 size 超限的 FileHeader（不需要真实内容，只看 Size 字段）
	fh := &multipart.FileHeader{
		Filename: "big.png",
		Header:   make(textproto.MIMEHeader),
		Size:     maxMediaSize + 1,
	}
	fh.Header.Set("Content-Type", "image/png")

	_, err := svc.Upload(context.Background(), fh)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("expected ErrFileTooLarge, got %v", err)
	}
}

func TestMediaService_Upload_InvalidFileType(t *testing.T) {
	// Scenario：不在白名单的 mime_type 返回 ErrInvalidFileType
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	fh := createFileHeader(t, "malware.exe", "application/octet-stream", []byte("MZ\x90\x00"))

	_, err := svc.Upload(context.Background(), fh)
	if !errors.Is(err, ErrInvalidFileType) {
		t.Errorf("expected ErrInvalidFileType, got %v", err)
	}
}

func TestMediaService_Upload_RepoCreateError(t *testing.T) {
	// Scenario：写库失败返回错误 + 清理已落盘文件
	repo := newMockMediaRepository()
	repo.createErr = errors.New("db down")
	svc, uploadPath := newMediaServiceForTest(t, repo)

	content := createPNGBytes(t)
	fh := createFileHeader(t, "avatar.png", "image/png", content)

	_, err := svc.Upload(context.Background(), fh)
	if err == nil {
		t.Fatal("expected error when repo.Create fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped createErr, got %v", err)
	}

	// 验证孤儿文件已被清理
	entries, _ := os.ReadDir(uploadPath)
	if len(entries) != 0 {
		t.Errorf("expected 0 files in upload dir after Create failure (cleanup), got %d", len(entries))
	}
}

func TestMediaService_Upload_SVGNoDimensions(t *testing.T) {
	// Scenario：svg 文件宽高为 nil（image.DecodeConfig 不解析 svg）
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	svgContent := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><rect/></svg>`)
	fh := createFileHeader(t, "logo.svg", "image/svg+xml", svgContent)

	item, err := svc.Upload(context.Background(), fh)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.MimeType != "image/svg+xml" {
		t.Errorf("expected mime_type image/svg+xml, got %s", item.MimeType)
	}
	if item.Width != nil || item.Height != nil {
		t.Errorf("expected nil dimensions for svg, got width=%v height=%v", item.Width, item.Height)
	}
}

func TestMediaService_Upload_MimeTypeFromExtension(t *testing.T) {
	// Scenario：扩展名优先推断 mime_type（Header 的 Content-Type 不匹配扩展名时）
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	content := createPNGBytes(t)
	// Header 设 application/octet-stream，但扩展名 .png，应推断为 image/png
	fh := createFileHeader(t, "pic.png", "application/octet-stream", content)

	item, err := svc.Upload(context.Background(), fh)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.MimeType != "image/png" {
		t.Errorf("expected mime_type image/png (from extension), got %s", item.MimeType)
	}
}

// --- List 测试 ---

func TestMediaService_List_Success(t *testing.T) {
	// Scenario：返回媒体列表，含分页
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	now := time.Now()
	repo.medias[1] = &model.Media{ID: 1, Filename: "a.png", OriginalName: "a.png", MimeType: "image/png", Size: 100, UploadedAt: now}
	repo.medias[2] = &model.Media{ID: 2, Filename: "b.png", OriginalName: "b.png", MimeType: "image/png", Size: 200, UploadedAt: now}

	resp, err := svc.List(context.Background(), MediaListParams{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Pagination.Total != 2 {
		t.Errorf("expected total 2, got %d", resp.Pagination.Total)
	}
	if len(resp.Data) != 2 {
		t.Errorf("expected 2 items, got %d", len(resp.Data))
	}
	// 验证 URL 拼接
	for _, item := range resp.Data {
		if item.URL != fmt.Sprintf("/api/media/%d", item.ID) {
			t.Errorf("expected URL /api/media/%d, got %s", item.ID, item.URL)
		}
	}
}

func TestMediaService_List_DefaultPagination(t *testing.T) {
	// Scenario：page/pageSize < 1 时用默认值
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	resp, err := svc.List(context.Background(), MediaListParams{Page: 0, PageSize: 0})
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

func TestMediaService_List_TypeImageFilter(t *testing.T) {
	// Scenario：type=image 时按 mime_type 前缀 "image/" 筛选
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	now := time.Now()
	repo.medias[1] = &model.Media{ID: 1, MimeType: "image/png", UploadedAt: now}
	repo.medias[2] = &model.Media{ID: 2, MimeType: "image/jpeg", UploadedAt: now}
	repo.medias[3] = &model.Media{ID: 3, MimeType: "video/mp4", UploadedAt: now}

	resp, err := svc.List(context.Background(), MediaListParams{Page: 1, PageSize: 10, Type: "image"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 只返回 image/* 类型（2 个）
	if resp.Pagination.Total != 2 {
		t.Errorf("expected total 2 for image filter, got %d", resp.Pagination.Total)
	}
	// 验证 repo 收到的 MimeTypePrefix
	if repo.listParams.MimeTypePrefix != "image/" {
		t.Errorf("expected MimeTypePrefix image/, got %s", repo.listParams.MimeTypePrefix)
	}
}

func TestMediaService_List_RepoError(t *testing.T) {
	// Scenario：repo.List 失败时返回错误
	repo := newMockMediaRepository()
	repo.listErr = errors.New("db down")
	svc, _ := newMediaServiceForTest(t, repo)

	_, err := svc.List(context.Background(), MediaListParams{Page: 1, PageSize: 10})
	if err == nil {
		t.Fatal("expected error when repo.List fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped listErr, got %v", err)
	}
}

// --- Delete 测试 ---

func TestMediaService_Delete_Success(t *testing.T) {
	// Scenario：删除记录 + 本地文件
	repo := newMockMediaRepository()
	svc, uploadPath := newMediaServiceForTest(t, repo)

	// 先上传一个文件
	content := createPNGBytes(t)
	fh := createFileHeader(t, "avatar.png", "image/png", content)
	item, err := svc.Upload(context.Background(), fh)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	// 验证文件存在
	dstPath := filepath.Join(uploadPath, item.Filename)
	if _, err := os.Stat(dstPath); err != nil {
		t.Fatalf("file should exist before delete: %v", err)
	}

	// 删除
	if err := svc.Delete(context.Background(), item.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 验证文件已删
	if _, err := os.Stat(dstPath); !os.IsNotExist(err) {
		t.Errorf("file should be deleted, got err: %v", err)
	}
	// 验证 DB 记录已删
	if _, ok := repo.medias[item.ID]; ok {
		t.Error("media record should be deleted from repo")
	}
}

func TestMediaService_Delete_NotFound(t *testing.T) {
	// Scenario：不存在的 ID 返回 ErrNotFound
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	err := svc.Delete(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestMediaService_Delete_FileMissing(t *testing.T) {
	// Scenario：文件不存在时只删库记录（不报错）
	repo := newMockMediaRepository()
	svc, uploadPath := newMediaServiceForTest(t, repo)

	// 直接在 repo 中插入记录（不实际上传文件）
	now := time.Now()
	filename := "ghost.png"
	repo.medias[1] = &model.Media{ID: 1, Filename: filename, MimeType: "image/png", UploadedAt: now}

	// 文件不存在，Delete 应成功（忽略文件缺失）
	if err := svc.Delete(context.Background(), 1); err != nil {
		t.Fatalf("unexpected error when file missing: %v", err)
	}
	// 验证 DB 记录已删
	if _, ok := repo.medias[1]; ok {
		t.Error("media record should be deleted even if file missing")
	}
	// uploadPath 下不应有该文件
	if _, err := os.Stat(filepath.Join(uploadPath, filename)); !os.IsNotExist(err) {
		t.Errorf("file should not exist, got err: %v", err)
	}
}

func TestMediaService_Delete_RepoGetError(t *testing.T) {
	// Scenario：repo.GetByID 失败时返回错误
	repo := newMockMediaRepository()
	repo.getByIDErr = errors.New("db down")
	svc, _ := newMediaServiceForTest(t, repo)

	err := svc.Delete(context.Background(), 1)
	if err == nil {
		t.Fatal("expected error when repo.GetByID fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped getByIDErr, got %v", err)
	}
}

func TestMediaService_Delete_RepoDeleteError(t *testing.T) {
	// Scenario：repo.Delete 失败时返回错误
	repo := newMockMediaRepository()
	repo.deleteErr = errors.New("delete failed")
	svc, _ := newMediaServiceForTest(t, repo)

	// 插入一条记录（含文件名，但文件不存在——Delete 会先尝试删文件再删 DB）
	now := time.Now()
	repo.medias[1] = &model.Media{ID: 1, Filename: "x.png", MimeType: "image/png", UploadedAt: now}

	err := svc.Delete(context.Background(), 1)
	if err == nil {
		t.Fatal("expected error when repo.Delete fails, got nil")
	}
	if !strings.Contains(err.Error(), "delete failed") {
		t.Errorf("expected wrapped deleteErr, got %v", err)
	}
}

// --- GetByID 测试 ---

func TestMediaService_GetByID_Success(t *testing.T) {
	// Scenario：返回媒体原始记录
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	now := time.Now()
	repo.medias[1] = &model.Media{
		ID: 1, Filename: "a.png", OriginalName: "a.png",
		MimeType: "image/png", Size: 100, UploadedAt: now,
	}

	media, err := svc.GetByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if media == nil {
		t.Fatal("expected non-nil media")
	}
	if media.ID != 1 {
		t.Errorf("expected ID 1, got %d", media.ID)
	}
	if media.Filename != "a.png" {
		t.Errorf("expected filename a.png, got %s", media.Filename)
	}
}

func TestMediaService_GetByID_NotFound(t *testing.T) {
	// Scenario：不存在的 ID 返回 ErrNotFound
	repo := newMockMediaRepository()
	svc, _ := newMediaServiceForTest(t, repo)

	_, err := svc.GetByID(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestMediaService_GetByID_RepoError(t *testing.T) {
	// Scenario：repo.GetByID 失败时返回错误
	repo := newMockMediaRepository()
	repo.getByIDErr = errors.New("db down")
	svc, _ := newMediaServiceForTest(t, repo)

	_, err := svc.GetByID(context.Background(), 1)
	if err == nil {
		t.Fatal("expected error when repo.GetByID fails, got nil")
	}
	if !strings.Contains(err.Error(), "db down") {
		t.Errorf("expected wrapped getByIDErr, got %v", err)
	}
}

// --- 辅助函数测试 ---

func TestInferMimeType(t *testing.T) {
	// Scenario：扩展名优先，未知扩展名回退 Header
	cases := []struct {
		name     string
		filename string
		headerCT string
		want     string
	}{
		{"png from ext", "a.png", "application/octet-stream", "image/png"},
		{"jpg from ext", "a.jpg", "", "image/jpeg"},
		{"gif from ext", "a.gif", "", "image/gif"},
		{"unknown ext falls back to header", "a.zzzunknown", "image/webp", "image/webp"},
		{"no ext falls back to header", "noext", "image/svg+xml", "image/svg+xml"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fh := &multipart.FileHeader{
				Filename: c.filename,
				Header:   make(textproto.MIMEHeader),
			}
			if c.headerCT != "" {
				fh.Header.Set("Content-Type", c.headerCT)
			}
			got := inferMimeType(fh)
			if got != c.want {
				t.Errorf("inferMimeType(%q) = %q, want %q", c.filename, got, c.want)
			}
		})
	}
}

func TestGenerateMediaUUID(t *testing.T) {
	// Scenario：返回 32 字符 hex 字符串，且多次调用不重复
	u1 := generateMediaUUID()
	u2 := generateMediaUUID()
	if len(u1) != 32 {
		t.Errorf("expected 32-char uuid, got %d chars: %s", len(u1), u1)
	}
	if u1 == u2 {
		t.Errorf("expected different uuids, got same: %s", u1)
	}
}

func TestParseImageDimensions_NonImage(t *testing.T) {
	// Scenario：非 image/* 类型返回 nil
	// 直接调用 parseImageDimensions（无需真实文件，因为 mimeType 非 image 前缀直接返回）
	w, h := parseImageDimensions("/nonexistent", "application/pdf")
	if w != nil || h != nil {
		t.Errorf("expected nil for non-image, got w=%v h=%v", w, h)
	}
}

func TestParseImageDimensions_SVG(t *testing.T) {
	// Scenario：svg 跳过解析，返回 nil
	w, h := parseImageDimensions("/nonexistent", "image/svg+xml")
	if w != nil || h != nil {
		t.Errorf("expected nil for svg, got w=%v h=%v", w, h)
	}
}

func TestParseImageDimensions_FileMissing(t *testing.T) {
	// Scenario：文件不存在时返回 nil（降级处理）
	w, h := parseImageDimensions("/nonexistent/path/to/file.png", "image/png")
	if w != nil || h != nil {
		t.Errorf("expected nil for missing file, got w=%v h=%v", w, h)
	}
}

func TestParseImageDimensions_RealPNG(t *testing.T) {
	// Scenario：真实 PNG 文件应解析出宽高
	// 写一个 2x3 的 PNG 到临时文件
	content := createPNGBytes(t)
	tmpFile := filepath.Join(t.TempDir(), "test.png")
	if err := os.WriteFile(tmpFile, content, 0o644); err != nil {
		t.Fatalf("write tmp file: %v", err)
	}
	w, h := parseImageDimensions(tmpFile, "image/png")
	if w == nil || *w != 2 {
		t.Errorf("expected width 2, got %v", w)
	}
	if h == nil || *h != 3 {
		t.Errorf("expected height 3, got %v", h)
	}
}

func TestToMediaItem(t *testing.T) {
	// Scenario：URL 用 /api/media/{id} 拼
	now := time.Now()
	w := 100
	h := 200
	m := &model.Media{
		ID:           42,
		Filename:     "abc.png",
		OriginalName: "upload.png",
		MimeType:     "image/png",
		Size:         1024,
		Width:        &w,
		Height:       &h,
		UploadedAt:   now,
	}
	item := toMediaItem(m)
	if item.ID != 42 {
		t.Errorf("expected ID 42, got %d", item.ID)
	}
	if item.URL != "/api/media/42" {
		t.Errorf("expected URL /api/media/42, got %s", item.URL)
	}
	if item.Filename != "abc.png" {
		t.Errorf("expected filename abc.png, got %s", item.Filename)
	}
	if item.Width == nil || *item.Width != 100 {
		t.Errorf("expected width 100, got %v", item.Width)
	}
}
