// Package controller
// media_controller.go 实现媒体文件相关的 HTTP handler。
//
// 路由分组：
//   - 公开只读（GET /api/media/:id，文件流返回）
//   - 管理员读写（GET/POST/DELETE /api/admin/media[/:id]）
//
// controller 依赖 service.MediaService 接口与 *config.Config（取媒体存储路径）。
// 媒体不走 Redis 缓存（spec 缓存策略：走 HTTP 缓存，Cache-Control immutable）。
//
// 注：PublicGetByID 需要读本地文件流，文件路径由 cfg.Media.UploadPath + media.Filename 拼接。
// controller 持有 uploadPath 是 media 场景的特殊处理（文件 IO 不适合放在 service 层），
// 其他 controller 仍只依赖 service 接口。
package controller

import (
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/httpx"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// MediaController 处理媒体文件相关的 HTTP 请求。
type MediaController struct {
	svc        service.MediaService
	uploadPath string // 媒体文件落盘根目录，来自 cfg.Media.UploadPath
}

// NewMediaController 构造一个 MediaController。
//
// cfg 用于取出 Media.UploadPath；不持有整个 cfg，仅取所需字段（最小依赖）。
func NewMediaController(svc service.MediaService, cfg *config.Config) *MediaController {
	return &MediaController{svc: svc, uploadPath: cfg.Media.UploadPath}
}

// PublicGetByID 处理 GET /api/media/:id。
//
// 公开访问媒体文件：读文件流返回，Content-Type 按 mime_type，
// Cache-Control: public, max-age=31536000（媒体文件 immutable，spec 第 12 接口）。
//
// 实现说明：
//   - 先调 service.GetByID 取 media 元数据（含 Filename / MimeType）；
//   - 用 uploadPath + Filename 拼接文件路径，调 gin c.File 返回文件流；
//   - 提前设置 Content-Type 与 Cache-Control，http.ServeFile 会尊重已设置的 Content-Type；
//   - 文件不存在时 c.File 返回 404（孤儿记录场景，spec 第 20 接口说明文件可能丢失）。
func (mc *MediaController) PublicGetByID(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	media, err := mc.svc.GetByID(c.Request.Context(), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	c.Header("Content-Type", media.MimeType)
	c.Header("Cache-Control", "public, max-age=31536000")
	c.File(filepath.Join(mc.uploadPath, media.Filename))
}

// AdminList 处理 GET /api/admin/media。
//
// 返回媒体列表（分页/搜索/排序），不走缓存。spec 第 18 接口。
// 查询参数：page/page_size/q/type(all|image)/sort(latest|name|size)。
func (mc *MediaController) AdminList(c *gin.Context) {
	page, pageSize, err := httpx.Parse(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	params := service.MediaListParams{
		Q:        c.Query("q"),
		Type:     c.DefaultQuery("type", "all"),
		Sort:     c.DefaultQuery("sort", "latest"),
		Page:     page,
		PageSize: pageSize,
	}
	resp, err := mc.svc.List(c.Request.Context(), params)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.SuccessWithPagination(c, resp.Data, httpx.Pagination{
		Page:     resp.Pagination.Page,
		PageSize: resp.Pagination.PageSize,
		Total:    resp.Pagination.Total,
	})
}

// AdminUpload 处理 POST /api/admin/media。
//
// 上传单个媒体文件（multipart/form-data，字段 file），返回 201 + 媒体元数据。
// spec 第 19 接口。错误码：文件过大 413 + FILE_TOO_LARGE；类型不允许 400 + INVALID_FILE_TYPE
// （由 httpx.WrapServiceError 自动映射 service.ErrFileTooLarge / service.ErrInvalidFileType）。
func (mc *MediaController) AdminUpload(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		httpx.Error(c, httpx.NewBadRequest("INVALID_REQUEST", "file field is required"))
		return
	}
	item, err := mc.svc.Upload(c.Request.Context(), fileHeader)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, item)
}

// AdminDelete 处理 DELETE /api/admin/media/:id。
//
// 删除媒体记录 + 本地文件（文件不存在时只删库记录），返回 204 No Content。
// spec 第 20 接口。
func (mc *MediaController) AdminDelete(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	if err := mc.svc.Delete(c.Request.Context(), id); err != nil {
		httpx.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
