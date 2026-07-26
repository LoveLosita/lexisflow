// Package controller
// tag_controller.go 实现标签相关的 HTTP handler。
//
// 路由分组：
//   - 公开只读（GET /api/tags, GET /api/tags/:slug, GET /api/tags/:slug/posts）
//   - 管理员只读（GET /api/admin/tags，编辑器自动补全用）
//
// controller 只依赖 service.TagService 接口，不感知 repository / gorm / redis。
package controller

import (
	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/httpx"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// TagController 处理标签相关的 HTTP 请求。
type TagController struct {
	svc service.TagService
}

// NewTagController 构造一个 TagController。
func NewTagController(svc service.TagService) *TagController {
	return &TagController{svc: svc}
}

// ListCloud 处理 GET /api/tags。
//
// 返回标签云（含 count 与 size 分级），走缓存。spec 第 7 接口。
func (tc *TagController) ListCloud(c *gin.Context) {
	items, err := tc.svc.ListCloud(c.Request.Context())
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, items)
}

// GetBySlug 处理 GET /api/tags/:slug。
//
// 返回标签详情（含 count 与 description），走缓存。未找到返回 404。spec 第 8 接口。
func (tc *TagController) GetBySlug(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		httpx.Error(c, httpx.ErrInvalidRequest)
		return
	}
	detail, err := tc.svc.GetBySlug(c.Request.Context(), slug)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, detail)
}

// ListPostsByTagSlug 处理 GET /api/tags/:slug/posts。
//
// 返回该标签下已发布文章列表（分页，轻量 DTO + tags），走缓存。spec 第 9 接口。
func (tc *TagController) ListPostsByTagSlug(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		httpx.Error(c, httpx.ErrInvalidRequest)
		return
	}
	page, pageSize, err := httpx.Parse(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	resp, err := tc.svc.ListPostsByTagSlug(c.Request.Context(), slug, page, pageSize)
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

// AdminListAll 处理 GET /api/admin/tags。
//
// 返回所有标签（编辑器自动补全用，不分页）。响应不含 count/size（管理端不需要）。
// spec 第 17 接口。
func (tc *TagController) AdminListAll(c *gin.Context) {
	tags, err := tc.svc.ListAllForAdmin(c.Request.Context())
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, tags)
}
