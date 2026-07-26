// Package router 负责装配 HTTP 路由。
//
// 职责：
//   - NewEngine 创建 gin engine，应用全局中间件（Recovery + Logger + 调用方追加的）；
//   - RegisterRoutes 注册业务路由，区分 public（无需认证）与 admin（JWT 认证）两组。
//
// 路由分组约定（spec API 设计）：
//   - public: /api/auth/login, /api/posts, /api/posts/:slug, /api/health
//   - admin:  /api/admin/posts[/id]，应用 auth.RequireAuth 中间件
package router

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/LoveLosita/lexisflow/internal/auth"
	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/controller"
	"github.com/LoveLosita/lexisflow/internal/middleware"
)

// RouteDeps 聚合路由装配所需的全部依赖。
//
// 由阶段 5 的 app.go 通过 fx 构造后传入 RegisterRoutes。
type RouteDeps struct {
	Health *controller.HealthController
	Post   *controller.PostController
	Auth   *controller.AuthController
	Signer *auth.Signer
	Tag    *controller.TagController
	Media  *controller.MediaController
	Site   *controller.SiteController
	Stats  *controller.StatsController
	Search *controller.SearchController
}

// NewEngine 根据环境创建 gin engine 并应用默认中间件。
//
// 中间件顺序（先 Use 先执行）：
//  1. Recovery（最外层，捕获后续所有 panic）；
//  2. Logger（记录请求日志）；
//  3. 调用方传入的额外中间件（如 CORS、trace 等，按传入顺序追加）。
//
// 环境配置：cfg.App.Environment != "dev" 时启用 ReleaseMode（减少 gin 调试日志）。
func NewEngine(cfg *config.Config, logger *zap.Logger, middlewares ...gin.HandlerFunc) *gin.Engine {
	if cfg.App.Environment != "dev" {
		gin.SetMode(gin.ReleaseMode)
	}
	engine := gin.New()
	engine.Use(middleware.Recovery(logger))
	engine.Use(middleware.Logger(logger))
	engine.Use(middlewares...)
	return engine
}

// RegisterRoutes 注册业务路由。
//
// public 组：无需认证即可访问（登录、公开文章、健康检查）。
// admin 组：需携带有效 JWT，由 auth.RequireAuth 中间件校验。
//
// 路由冲突说明：
//   - /api/posts/:slug 与 /api/posts/:slug/related 是父子关系（related 是 :slug 的静态子路径），
//     gin radix tree 支持，不会冲突；
//   - /api/search 与 /api/search/popular 同理（popular 是 search 的静态子路径）。
//   - /api/archive 独立挂在 /api 下，避免与 /api/posts/:slug 同级 wildcard 冲突。
func RegisterRoutes(engine *gin.Engine, deps RouteDeps) {
	api := engine.Group("/api")

	// public 路由
	api.POST("/auth/login", deps.Auth.Login)
	api.GET("/health", deps.Health.Health)

	// 文章相关公开路由
	api.GET("/posts", deps.Post.ListPublished)
	api.GET("/posts/:slug", deps.Post.GetBySlug)
	api.GET("/posts/:slug/related", deps.Post.Related)
	api.GET("/archive", deps.Post.Archive)

	// 搜索
	api.GET("/search", deps.Search.Search)
	api.GET("/search/popular", deps.Search.PopularTerms)

	// 标签
	api.GET("/tags", deps.Tag.ListCloud)
	api.GET("/tags/:slug", deps.Tag.GetBySlug)
	api.GET("/tags/:slug/posts", deps.Tag.ListPostsByTagSlug)

	// 站点信息与友链
	api.GET("/site/about", deps.Site.GetAbout)
	api.GET("/links", deps.Site.ListLinks)

	// 媒体文件（公开读，文件流返回）
	api.GET("/media/:id", deps.Media.PublicGetByID)

	// admin 路由（JWT 认证）
	admin := api.Group("/admin")
	admin.Use(auth.RequireAuth(deps.Signer))
	{
		// 文章管理
		admin.GET("/posts", deps.Post.AdminList)
		admin.GET("/posts/:id", deps.Post.AdminGetByID)
		admin.POST("/posts", deps.Post.Create)
		admin.PUT("/posts/:id", deps.Post.Update)
		admin.DELETE("/posts/:id", deps.Post.Delete)

		// 标签管理（编辑器自动补全，不分页）
		admin.GET("/tags", deps.Tag.AdminListAll)

		// 媒体管理
		admin.GET("/media", deps.Media.AdminList)
		admin.POST("/media", deps.Media.AdminUpload)
		admin.DELETE("/media/:id", deps.Media.AdminDelete)

		// 仪表盘统计
		admin.GET("/stats/overview", deps.Stats.Overview)
	}
}
