// Package controller
// search_controller.go 实现搜索相关的 HTTP handler。
//
// 路由分组：
//   - 公开只读（GET /api/search, GET /api/search/popular）
//
// controller 只依赖 service.SearchService 接口。
// Search 不走缓存（高频变化、参数组合多）；PopularTerms 走缓存（单 key）。
package controller

import (
	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/httpx"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// SearchController 处理搜索相关的 HTTP 请求。
type SearchController struct {
	svc service.SearchService
}

// NewSearchController 构造一个 SearchController。
func NewSearchController(svc service.SearchService) *SearchController {
	return &SearchController{svc: svc}
}

// Search 处理 GET /api/search?q=。
//
// 关键字搜索已发布文章（title + content_markdown），返回带高亮（<em> 标签）的分页结果。
// q 为空时返回 400 + INVALID_REQUEST（spec 第 5 接口：空关键字场景）。
//
// 注：service 层 Search 也会对 q 空返回 ErrInvalidInput，但 controller 层先判断
// 以返回 spec 要求的 INVALID_REQUEST 错误码（而非 INVALID_INPUT）。
func (sc *SearchController) Search(c *gin.Context) {
	q := c.Query("q")
	if q == "" {
		httpx.Error(c, httpx.NewBadRequest("INVALID_REQUEST", "q is required"))
		return
	}
	page, pageSize, err := httpx.Parse(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	resp, err := sc.svc.Search(c.Request.Context(), q, page, pageSize)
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

// PopularTerms 处理 GET /api/search/popular。
//
// 返回热门搜索词（走缓存，暂用最近文章的标签名近似）。spec 第 6 接口。
func (sc *SearchController) PopularTerms(c *gin.Context) {
	terms, err := sc.svc.PopularTerms(c.Request.Context())
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, terms)
}
