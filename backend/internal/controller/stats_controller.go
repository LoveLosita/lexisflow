// Package controller
// stats_controller.go 实现仪表盘统计相关的 HTTP handler。
//
// 路由分组：
//   - 管理员只读（GET /api/admin/stats/overview）
//
// controller 只依赖 service.StatsService 接口。统计接口不走缓存（管理端实时性要求）。
package controller

import (
	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/httpx"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// StatsController 处理仪表盘统计相关的 HTTP 请求。
type StatsController struct {
	svc service.StatsService
}

// NewStatsController 构造一个 StatsController。
func NewStatsController(svc service.StatsService) *StatsController {
	return &StatsController{svc: svc}
}

// Overview 处理 GET /api/admin/stats/overview。
//
// 返回仪表盘统计概览（四个绝对值 + 四个趋势项）。spec 第 13 接口。
func (sc *StatsController) Overview(c *gin.Context) {
	overview, err := sc.svc.Overview(c.Request.Context())
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, overview)
}
