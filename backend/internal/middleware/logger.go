// Package middleware 提供通用 gin 中间件：请求日志与 panic 恢复。
//
// 设计要点：
//   - Logger 基于 zap，按 HTTP 状态码分级（Info/Warn/Error）输出结构化日志；
//   - Recovery 捕获 handler panic，记录堆栈后返回 500 + INTERNAL_ERROR，避免进程崩溃。
package middleware

import (
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Logger 返回一个请求日志中间件。
//
// 记录字段：method、path、status、latency_ms、client_ip。
// 日志级别按状态码分级：
//   - status >= 500 → Error
//   - status >= 400 → Warn
//   - 其他 → Info
//
// latency 用毫秒（float64），博客场景下请求普遍 <100ms，毫秒精度足够。
func Logger(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery
		if raw != "" {
			path = path + "?" + raw
		}

		c.Next()

		status := c.Writer.Status()
		latency := time.Since(start)
		fields := []zap.Field{
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.Int("status", status),
			zap.Float64("latency_ms", float64(latency.Nanoseconds())/1e6),
			zap.String("client_ip", c.ClientIP()),
		}

		switch {
		case status >= 500:
			logger.Error("http request", fields...)
		case status >= 400:
			logger.Warn("http request", fields...)
		default:
			logger.Info("http request", fields...)
		}
	}
}
