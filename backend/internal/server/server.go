// Package server 管理 HTTP 服务器的生命周期。
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/LoveLosita/lexisflow/internal/auth"
	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/controller"
	"github.com/LoveLosita/lexisflow/internal/router"
)

// New 构造 HTTP 服务器，并通过 fx.Lifecycle 管理启停。
//
// 依赖注入说明：
//   - *config.Config:                配置（端口、优雅关闭超时等）
//   - *zap.Logger:                   日志
//   - *controller.HealthController:  健康检查路由
//   - *controller.PostController:    文章路由
//   - *controller.AuthController:    认证路由
//   - *controller.TagController:     标签路由
//   - *controller.MediaController:   媒体路由
//   - *controller.SiteController:    站点信息与友链路由
//   - *controller.StatsController:   仪表盘统计路由
//   - *controller.SearchController:  搜索路由
//   - *auth.Signer:                  JWT 签发/解析（admin 组中间件用）
//
// 返回的 *http.Server 仅作为依赖图锚点，由 fx 控制其生命周期。
func New(
	lc fx.Lifecycle,
	cfg *config.Config,
	logger *zap.Logger,
	hc *controller.HealthController,
	pc *controller.PostController,
	ac *controller.AuthController,
	tag *controller.TagController,
	media *controller.MediaController,
	site *controller.SiteController,
	stats *controller.StatsController,
	search *controller.SearchController,
	signer *auth.Signer,
) *http.Server {
	// NewEngine 内部已 Use Recovery 与 Logger 中间件，此处不再重复传入
	engine := router.NewEngine(cfg, logger)
	router.RegisterRoutes(engine, router.RouteDeps{
		Health: hc,
		Post:   pc,
		Auth:   ac,
		Tag:    tag,
		Media:  media,
		Site:   site,
		Stats:  stats,
		Search: search,
		Signer: signer,
	})

	addr := fmt.Sprintf(":%d", cfg.HTTP.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			// 在 goroutine 中启动，避免阻塞 fx 启动流程
			go func() {
				logger.Info("http server listening", zap.String("addr", addr))
				if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
					logger.Error("http server error", zap.Error(err))
				}
			}()
			return nil
		},
		OnStop: func(_ context.Context) error {
			shutdownCtx, cancel := context.WithTimeout(
				context.Background(),
				time.Duration(cfg.HTTP.ShutdownTimeout)*time.Second,
			)
			defer cancel()
			logger.Info("http server shutting down")
			return srv.Shutdown(shutdownCtx)
		},
	})

	return srv
}
