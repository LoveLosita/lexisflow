package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // 注册 gif decoder，供 image.DecodeConfig 使用
	_ "image/jpeg" // 注册 jpeg decoder
	_ "image/png"  // 注册 png decoder
	"io"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// 媒体上传约束（spec 第 19 接口 POST /api/admin/media）。
const (
	// maxMediaSize 单文件大小上限：10MB。
	maxMediaSize = 10 * 1024 * 1024
)

// allowedMimeTypes 允许上传的 mime_type 白名单（spec 第 19 接口）。
// svg 是 XML 而非光栅图，webp 标准库无 decoder，两者均允许上传但宽高解析会降级为 nil。
var allowedMimeTypes = map[string]bool{
	"image/jpeg":    true,
	"image/png":     true,
	"image/gif":     true,
	"image/webp":    true,
	"image/svg+xml": true,
}

// ErrFileTooLarge 表示上传文件超过大小限制（spec 第 19 接口：413 + FILE_TOO_LARGE）。
// controller 层通过 errors.Is(err, ErrFileTooLarge) 精确映射为 413 状态码。
var ErrFileTooLarge = errors.New("file too large")

// ErrInvalidFileType 表示上传文件类型不在白名单（spec 第 19 接口：400 + INVALID_FILE_TYPE）。
// 与通用的 ErrInvalidInput 区分，便于 httpx.WrapServiceError 精确映射错误码。
var ErrInvalidFileType = errors.New("invalid file type")

// MediaService 定义媒体文件业务逻辑接口。
//
// 依赖 repository.MediaRepository 与媒体存储路径（config.Media.UploadPath）。
// 媒体不走 Redis 缓存（spec 缓存策略：媒体走 HTTP 缓存，Cache-Control immutable）。
type MediaService interface {
	// Upload 上传单个媒体文件，落盘 + 写库，返回 MediaItem DTO。
	Upload(ctx context.Context, fileHeader *multipart.FileHeader) (*MediaItem, error)
	// List 返回媒体列表（管理端，分页/搜索/排序，不走缓存）。
	List(ctx context.Context, params MediaListParams) (*PaginatedResponse[MediaItem], error)
	// Delete 删除媒体记录 + 本地文件（文件不存在时只删库记录）。
	Delete(ctx context.Context, id uint64) error
	// GetByID 返回媒体原始记录（公开访问流，controller 读文件流并设置 Content-Type）。
	GetByID(ctx context.Context, id uint64) (*model.Media, error)
}

type mediaService struct {
	repo       repository.MediaRepository
	uploadPath string // 文件存储根目录（config.Media.UploadPath）
}

// NewMediaService 构造一个 MediaService 实现。
//
// uploadPath 来自 cfg.Media.UploadPath，默认 "./uploads"（相对 backend 工作目录）。
// 不持有 Cache / cacheLoader：媒体不走 Redis（spec 缓存策略章节明确）。
func NewMediaService(repo repository.MediaRepository, cfg *config.Config) MediaService {
	return &mediaService{
		repo:       repo,
		uploadPath: cfg.Media.UploadPath,
	}
}

// Upload 上传媒体文件。
//
// 流程（spec 第 19 接口）：
//  1. 校验文件大小 ≤ 10MB，超出返回 ErrFileTooLarge
//  2. 推断 mime_type（扩展名优先，回退 multipart Header），校验在白名单内
//  3. 生成 filename：UUID v4（32 hex）+ 原扩展名
//  4. 保存文件到 uploadPath（MkdirAll 确保目录存在）
//  5. 图片类型（svg 除外）用 image.DecodeConfig 解析宽高；webp 标准库无 decoder，降级 nil
//  6. 写库（URL 字段存空占位，service 层返回时用 /api/media/{id} 拼 URL）
//  7. 写库失败时清理已落盘文件（避免孤儿文件）
//  8. 返回 MediaItem DTO（URL = /api/media/{id}）
func (s *mediaService) Upload(ctx context.Context, fileHeader *multipart.FileHeader) (*MediaItem, error) {
	// 1. 校验文件大小
	if fileHeader.Size > maxMediaSize {
		return nil, fmt.Errorf("%w: file size %d exceeds limit %d", ErrFileTooLarge, fileHeader.Size, maxMediaSize)
	}

	// 2. 推断并校验 mime_type
	mimeType := inferMimeType(fileHeader)
	if !allowedMimeTypes[mimeType] {
		return nil, fmt.Errorf("%w: mime type %q not allowed", ErrInvalidFileType, mimeType)
	}

	// 3. 生成 filename（UUID + 原扩展名）
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	filename := generateMediaUUID() + ext

	// 4. 保存文件到 uploadPath
	if err := os.MkdirAll(s.uploadPath, 0o755); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	dstPath := filepath.Join(s.uploadPath, filename)
	if err := saveMultipartFile(fileHeader, dstPath); err != nil {
		return nil, err
	}

	// 5. 解析图片宽高（svg 跳过；webp 标准库无 decoder，DecodeConfig 失败降级 nil）
	width, height := parseImageDimensions(dstPath, mimeType)

	// 6. 构造并写入 media 记录
	// URL 字段存空占位：spec 说 url 是 /api/media/:id，id 在 Create 后才有，
	// service 层返回 MediaItem 时用 id 拼 URL，避免 Create 后再 Update 二次写库。
	media := &model.Media{
		Filename:     filename,
		OriginalName: fileHeader.Filename,
		MimeType:     mimeType,
		Size:         fileHeader.Size,
		URL:          "",
		Width:        width,
		Height:       height,
		UploadedAt:   time.Now(),
	}
	if err := s.repo.Create(ctx, media); err != nil {
		// 7. 写库失败时清理已落盘文件，避免孤儿文件
		_ = os.Remove(dstPath)
		return nil, err
	}

	// 8. 返回 MediaItem（URL 用 id 拼）
	item := toMediaItem(media)
	return &item, nil
}

// List 返回媒体列表（管理端，不走缓存）。
//
// service 层接收 page/page_size（对齐 spec 查询参数），内部转为 repository.MediaListParams
// 的 offset/limit。Type=image 时按 mime_type 前缀 "image/" 筛选。
func (s *mediaService) List(ctx context.Context, params MediaListParams) (*PaginatedResponse[MediaItem], error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PageSize < 1 {
		params.PageSize = 20
	}
	offset := (params.Page - 1) * params.PageSize

	repoParams := repository.MediaListParams{
		Query:  params.Q,
		Sort:   params.Sort,
		Offset: offset,
		Limit:  params.PageSize,
	}
	if params.Type == "image" {
		repoParams.MimeTypePrefix = "image/"
	}

	media, total, err := s.repo.List(ctx, repoParams)
	if err != nil {
		return nil, err
	}

	items := make([]MediaItem, len(media))
	for i := range media {
		items[i] = toMediaItem(&media[i])
	}

	return &PaginatedResponse[MediaItem]{
		Data:       items,
		Pagination: Pagination{Page: params.Page, PageSize: params.PageSize, Total: total},
	}, nil
}

// Delete 删除媒体记录 + 本地文件。
//
// 文件不存在时只删库记录（不报错，spec 第 20 接口说明）。
// 文件删除失败不阻塞 DB 删除（DB 记录是主，文件是辅），静默忽略。
// 媒体不走 Redis 缓存，无需失效缓存。
func (s *mediaService) Delete(ctx context.Context, id uint64) error {
	media, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if media == nil {
		return ErrNotFound
	}

	// 删除本地文件（不存在时忽略错误）
	if media.Filename != "" {
		path := filepath.Join(s.uploadPath, media.Filename)
		if rmErr := os.Remove(path); rmErr != nil && !os.IsNotExist(rmErr) {
			// 文件删除失败（权限/IO 等）不阻塞 DB 删除，静默忽略
			// service 无 logger，未来加日志时可在此记录
		}
	}

	return s.repo.Delete(ctx, id)
}

// GetByID 返回媒体原始记录（公开访问流）。
//
// controller 层负责读文件流并设置 Content-Type / Cache-Control（spec 第 12 接口）。
// 不走缓存（媒体走 HTTP 缓存，max-age=31536000）。
func (s *mediaService) GetByID(ctx context.Context, id uint64) (*model.Media, error) {
	media, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if media == nil {
		return nil, ErrNotFound
	}
	return media, nil
}

// =============================================================================
// 辅助函数
// =============================================================================

// toMediaItem 把 model.Media 转为 MediaItem DTO。
// URL 用 /api/media/{id} 拼（spec 第 12/18/19 接口）。
func toMediaItem(m *model.Media) MediaItem {
	return MediaItem{
		ID:           m.ID,
		Filename:     m.Filename,
		OriginalName: m.OriginalName,
		URL:          fmt.Sprintf("/api/media/%d", m.ID),
		MimeType:     m.MimeType,
		Size:         m.Size,
		Width:        m.Width,
		Height:       m.Height,
		UploadedAt:   m.UploadedAt,
	}
}

// inferMimeType 从文件扩展名推断 mime_type，失败时回退到 multipart Header 的 Content-Type。
//
// 优先用扩展名（更可靠，不依赖客户端 Header）；扩展名未知时用 Header 兜底。
func inferMimeType(fileHeader *multipart.FileHeader) string {
	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if ext != "" {
		if mt := mime.TypeByExtension(ext); mt != "" {
			return mt
		}
	}
	return fileHeader.Header.Get("Content-Type")
}

// generateMediaUUID 生成 32 字符 hex 的 UUID v4（无横线分隔）。
//
// 用 crypto/rand（标准库），不引入 google/uuid 依赖（KISS）。
// 极小概率 rand.Read 失败时用时间戳兜底，保证返回非空唯一值。
func generateMediaUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// 极小概率失败，用时间戳兜底（16 字节 hex = 32 字符）
		return fmt.Sprintf("%016x", time.Now().UnixNano())
	}
	// RFC 4122 v4：version 字段高位 4 bit 设为 0100，variant 字段高位 2 bit 设为 10
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b)
}

// parseImageDimensions 解析图片宽高。
//
// svg 跳过（XML 不是光栅图，无法 DecodeConfig）；非 image/* 类型返回 nil。
// 其他 image/* 类型尝试 image.DecodeConfig，失败时（如 webp 标准库无 decoder）返回 nil。
// 返回 *int 而非 int，与 model.Media.Width/Height 类型一致，nil 表示未解析。
func parseImageDimensions(path, mimeType string) (*int, *int) {
	if mimeType == "image/svg+xml" {
		return nil, nil
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	// image.DecodeConfig 返回 (Config, format, error)：format 为图片格式名（如 "jpeg"），
	// 错误时（如 webp 标准库无 decoder）降级为 nil（不报错）
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, nil
	}
	w := cfg.Width
	h := cfg.Height
	return &w, &h
}

// saveMultipartFile 把 multipart 上传的文件保存到 dstPath。
// 用 io.Copy 流式写入，避免一次性载入内存。
func saveMultipartFile(fileHeader *multipart.FileHeader, dstPath string) error {
	src, err := fileHeader.Open()
	if err != nil {
		return fmt.Errorf("open uploaded file: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("create destination file: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}
