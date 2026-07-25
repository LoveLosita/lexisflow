// Package controller 实现 HTTP 入口层。
//
// 三层分层约定：
//   - controller: HTTP 入口，参数解析与响应封装（本包）
//   - service:    业务逻辑
//   - repository: 数据访问
//
// 依赖方向：controller → service → repository
package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/service"
)

// HealthController 处理健康检查相关的 HTTP 请求。
type HealthController struct {
	svc service.HealthService
}

// NewHealthController 构造一个 HealthController。
func NewHealthController(svc service.HealthService) *HealthController {
	return &HealthController{svc: svc}
}

// Health 处理 GET /api/health。
//
// 返回完整健康状态结构（含 db/redis 字段）：
//
//	{"status":"ok","db":"ok","redis":"ok"}
//
// status="degraded"（DB 或 Redis 任一异常）时返回 503，否则 200。
// 响应体始终为完整结构，调用方也可通过字段判断具体异常项。
func (c *HealthController) Health(ctx *gin.Context) {
	status := c.svc.Check(ctx.Request.Context())
	code := http.StatusOK
	if status.Status == "degraded" {
		code = http.StatusServiceUnavailable // 503
	}
	ctx.JSON(code, status)
}
