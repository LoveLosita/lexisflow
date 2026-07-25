// Package middleware
// recovery.go 实现 panic 恢复中间件。
//
// 捕获 handler 中的 panic，记录堆栈与请求信息后返回 500 + INTERNAL_ERROR，
// 避免单个请求的 panic 导致整个进程崩溃（spec: 可观测性 - panic 恢复）。
package middleware

import (
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/LoveLosita/lexisflow/internal/httpx"
)

// Recovery 返回一个 panic 恢复中间件。
//
// 行为：
//   - defer recover() 捕获后续 handler 的 panic；
//   - 用 zap.Error 记录错误与堆栈（zap.Stack 自动捕获 stacktrace）；
//   - 通过 httpx.Error 返回 500 + INTERNAL_ERROR（不泄露 panic 细节给客户端）；
//   - c.Abort() 终止后续 handler 链。
//
// 注意：recover 只能捕获同一 goroutine 的 panic；handler 中启动的子 goroutine
// 的 panic 需自行 recover，本中间件无法捕获。
func Recovery(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rv := recover(); rv != nil {
				// 先记录堆栈（debug.Stack 返回调用栈字节切片）
				logger.Error("panic recovered",
					zap.Any("panic", rv),
					zap.String("method", c.Request.Method),
					zap.String("path", c.Request.URL.Path),
					zap.ByteString("stack", debug.Stack()),
				)
				// 已写入响应则不重复写（部分 handler 可能在 panic 前已 WriteHeader）
				if !c.Writer.Written() {
					httpx.Error(c, httpx.ErrInternal)
				}
				c.Abort()
			}
		}()
		c.Next()
	}
}
