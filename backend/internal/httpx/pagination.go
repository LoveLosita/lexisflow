// Package httpx
// pagination.go 实现分页参数解析与响应结构。
//
// 约定（spec D7）：
//   - 请求参数：?page=1&page_size=20
//   - 默认值：page=1、page_size=20
//   - 约束：page >= 1，1 <= page_size <= 100
//   - 响应结构：{"page": 1, "page_size": 20, "total": 150}
package httpx

import (
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Pagination 是分页响应结构，出现在列表响应的 pagination 字段中。
type Pagination struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

// 分页参数默认值与边界。
const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
)

// Parse 从 gin.Context 的 query 参数解析分页参数。
//
// 解析规则：
//   - page 缺失 → 默认 1；非整数 → 返回错误；
//   - page_size 缺失 → 默认 20；非整数 → 返回错误；
//   - page < 1 → 返回 INVALID_PAGINATION 错误；
//   - page_size < 1 或 > 100 → 返回 INVALID_PAGINATION 错误。
//
// 返回的 err 是 *AppError（400），可直接传给 httpx.Error。
func Parse(c *gin.Context) (page, pageSize int, err error) {
	page = defaultPage
	pageSize = defaultPageSize

	if raw := c.Query("page"); raw != "" {
		v, pErr := strconv.Atoi(raw)
		if pErr != nil {
			return 0, 0, NewBadRequest("INVALID_PAGINATION", fmt.Sprintf("invalid page: %q", raw))
		}
		page = v
	}

	if raw := c.Query("page_size"); raw != "" {
		v, pErr := strconv.Atoi(raw)
		if pErr != nil {
			return 0, 0, NewBadRequest("INVALID_PAGINATION", fmt.Sprintf("invalid page_size: %q", raw))
		}
		pageSize = v
	}

	if page < 1 {
		return 0, 0, NewBadRequest("INVALID_PAGINATION", fmt.Sprintf("page must be >= 1, got %d", page))
	}
	if pageSize < 1 || pageSize > maxPageSize {
		return 0, 0, NewBadRequest("INVALID_PAGINATION", fmt.Sprintf("page_size must be in [1, %d], got %d", maxPageSize, pageSize))
	}

	return page, pageSize, nil
}

// Offset 把 page/page_size 转换为 GORM 用的 offset。
// 调用方：repo.ListXxx(ctx, Offset(page, pageSize), pageSize)。
func Offset(page, pageSize int) int {
	return (page - 1) * pageSize
}
