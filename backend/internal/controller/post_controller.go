// Package controller
// post_controller.go 实现文章相关的 HTTP handler。
//
// 路由分组：
//   - 公开只读（GET /api/posts, GET /api/posts/:slug）
//   - 管理员读写（GET/POST/PUT/DELETE /api/admin/posts[/:id]）
//
// controller 只依赖 service.PostService 接口，不感知 repository / gorm / redis。
package controller

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/httpx"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// PostController 处理文章相关的 HTTP 请求。
type PostController struct {
	svc service.PostService
}

// NewPostController 构造一个 PostController。
func NewPostController(svc service.PostService) *PostController {
	return &PostController{svc: svc}
}

// createPostRequest 是创建文章的请求体。
//
// 字段用 snake_case JSON tag，与 spec API 设计一致。
// service.CreatePostInput 不带 JSON tag（保持 service 层协议无关），
// controller 负责把 HTTP 请求体转换成 service 输入。
type createPostRequest struct {
	Title           string   `json:"title" binding:"required"`
	Summary         string   `json:"summary"`
	ContentMarkdown string   `json:"content_markdown" binding:"required"`
	Slug            string   `json:"slug"`
	Status          string   `json:"status"`
	Tags            []string `json:"tags"`
}

// updatePostRequest 是更新文章的请求体。
//
// 字段均为可选（PUT 语义下，未传字段不更新）。
// binding:"required" 仅用于校验非空字段的格式，此处不强制任何字段必填。
// Tags 为 *[]string 以区分"未传"（nil，不更新）与"传空数组"（清空 tags）。
type updatePostRequest struct {
	Title           string    `json:"title"`
	Summary         string    `json:"summary"`
	ContentMarkdown string    `json:"content_markdown"`
	Slug            string    `json:"slug"`
	Status          string    `json:"status"`
	Tags            *[]string `json:"tags"`
}

// ListPublished 处理 GET /api/posts。
//
// 返回已发布文章列表（分页，轻量 DTO），支持 sort（recent/popular）与 tag（slug 筛选）。
func (pc *PostController) ListPublished(c *gin.Context) {
	page, pageSize, err := httpx.Parse(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	sort := c.DefaultQuery("sort", "recent")
	tag := c.Query("tag")

	posts, total, err := pc.svc.ListPublished(c.Request.Context(), httpx.Offset(page, pageSize), pageSize, sort, tag)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.SuccessWithPagination(c, posts, httpx.Pagination{
		Page:     page,
		PageSize: pageSize,
		Total:    total,
	})
}

// GetBySlug 处理 GET /api/posts/:slug。
//
// 返回已发布文章详情（走缓存）。draft 文章返回 404。
func (pc *PostController) GetBySlug(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		httpx.Error(c, httpx.ErrInvalidRequest)
		return
	}

	post, err := pc.svc.GetPublishedBySlug(c.Request.Context(), slug)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.Success(c, post)
}

// AdminList 处理 GET /api/admin/posts。
//
// 返回全部文章列表（含草稿，轻量 DTO），可按 status / q（搜索标题/摘要）/ tag（slug 筛选）过滤。
func (pc *PostController) AdminList(c *gin.Context) {
	page, pageSize, err := httpx.Parse(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	status := c.Query("status")
	q := c.Query("q")
	tag := c.Query("tag")

	posts, total, err := pc.svc.ListAll(c.Request.Context(), httpx.Offset(page, pageSize), pageSize, status, q, tag)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.SuccessWithPagination(c, posts, httpx.Pagination{
		Page:     page,
		PageSize: pageSize,
		Total:    total,
	})
}

// AdminGetByID 处理 GET /api/admin/posts/:id。
//
// 返回单篇文章详情（含草稿，全字段 + tags + toc）。
// 走 service.GetByIDForAdmin 返回 PostDetail DTO（含 tags 联表 / toc 反序列化），
// 满足 spec 第 15 接口"全字段 + tags"要求（编辑器回填需要 content_markdown）。
func (pc *PostController) AdminGetByID(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	detail, err := pc.svc.GetByIDForAdmin(c.Request.Context(), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.Success(c, detail)
}

// Archive 处理 GET /api/archive。
//
// 返回按年份分组的归档（不分页），走缓存。spec 第 4 接口。
// 路径独立挂在 /api/archive，避免与 /api/posts/:slug 的 gin wildcard 冲突。
func (pc *PostController) Archive(c *gin.Context) {
	years, err := pc.svc.Archive(c.Request.Context())
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, years)
}

// Related 处理 GET /api/posts/:slug/related。
//
// 返回与指定文章共享标签最多的 N 篇相关文章（排除自身），走缓存。spec 第 3 接口。
// 查询参数 limit（默认 5，最大 20）。:slug/related 是 :slug 的子路径，不与 :slug 冲突。
func (pc *PostController) Related(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		httpx.Error(c, httpx.ErrInvalidRequest)
		return
	}
	limit := 5
	if raw := c.Query("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			httpx.Error(c, httpx.NewBadRequest("INVALID_REQUEST", "invalid limit: "+raw))
			return
		}
		limit = v
	}
	if limit < 1 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}
	items, err := pc.svc.Related(c.Request.Context(), slug, limit)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, items)
}

// Create 处理 POST /api/admin/posts。
//
// 创建文章（草稿或已发布），返回 201 + 完整文章字段。
func (pc *PostController) Create(c *gin.Context) {
	var req createPostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.NewBadRequest("INVALID_REQUEST", err.Error()))
		return
	}

	post, err := pc.svc.Create(c.Request.Context(), service.CreatePostInput{
		Title:           req.Title,
		Summary:         req.Summary,
		ContentMarkdown: req.ContentMarkdown,
		Slug:            req.Slug,
		Status:          req.Status,
		Tags:            req.Tags,
	})
	if err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.Created(c, post)
}

// Update 处理 PUT /api/admin/posts/:id。
//
// 更新文章字段，返回更新后的完整文章。
func (pc *PostController) Update(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	var req updatePostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.NewBadRequest("INVALID_REQUEST", err.Error()))
		return
	}

	// Tags 为 *[]string：nil 表示不更新，非 nil（含空切片）表示同步为该集合
	var tags []string
	if req.Tags != nil {
		tags = *req.Tags
	}
	post, err := pc.svc.Update(c.Request.Context(), id, service.UpdatePostInput{
		Title:           req.Title,
		Summary:         req.Summary,
		ContentMarkdown: req.ContentMarkdown,
		Slug:            req.Slug,
		Status:          req.Status,
		Tags:            tags,
	})
	if err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.Success(c, post)
}

// Delete 处理 DELETE /api/admin/posts/:id。
//
// 删除文章，返回 {"deleted": true}。
func (pc *PostController) Delete(c *gin.Context) {
	id, err := parseIDParam(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	if err := pc.svc.Delete(c.Request.Context(), id); err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.Success(c, gin.H{"deleted": true})
}

// parseIDParam 从 :id 路径参数解析 uint64。
//
// 非法 ID 返回 INVALID_REQUEST（400），而非 NOT_FOUND，
// 因为格式错误属于客户端输入问题，不是资源不存在。
func parseIDParam(c *gin.Context) (uint64, error) {
	raw := c.Param("id")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, httpx.NewBadRequest("INVALID_REQUEST", "invalid id: "+raw)
	}
	return id, nil
}
