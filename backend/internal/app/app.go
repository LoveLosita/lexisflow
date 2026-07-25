// Package app 负责应用程序的装配与启动。
//
// 使用 uber/fx 进行依赖注入，所有构造函数在此注册，
// 通过 fx.Invoke 触发依赖图构造。
package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"

	"github.com/LoveLosita/lexisflow/internal/auth"
	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/controller"
	"github.com/LoveLosita/lexisflow/internal/database"
	"github.com/LoveLosita/lexisflow/internal/repository"
	"github.com/LoveLosita/lexisflow/internal/server"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// Run 加载配置、装配依赖并阻塞运行，直到收到中断信号。
func Run() error {
	cfg, err := config.Load("config/config.yaml")
	if err != nil {
		return err
	}

	logger, err := newLogger(cfg.App.Environment)
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()

	app := fx.New(
		fx.Provide(
			// 基础设施层
			func() *config.Config { return cfg },
			func() *zap.Logger { return logger },
			database.NewMySQL,
			database.NewRedis,

			// Repository 层（构造函数返回接口，fx 按接口类型注册）
			repository.NewPostRepository,
			repository.NewUserRepository,

			// Service 层依赖（无状态组件）
			service.NewMarkdownRenderer,
			// Cache：解析 cfg.Cache.TTL 并构造 redisCache，返回 service.Cache 接口
			// 必须在装配层包装——NewRedisCache 需要 time.Duration，而 TTL 配置是字符串
			func(cfg *config.Config, client *redis.Client) (service.Cache, error) {
				ttl, err := time.ParseDuration(cfg.Cache.TTL)
				if err != nil {
					return nil, fmt.Errorf("parse cache ttl %q: %w", cfg.Cache.TTL, err)
				}
				return service.NewRedisCache(client, ttl), nil
			},
			// Signer：从 cfg.JWT 构造 *auth.Signer
			// 必须在装配层包装——NewSigner 需要 secret/ttl 字符串，而非整个 *config.Config
			func(cfg *config.Config) (*auth.Signer, error) {
				return auth.NewSigner(cfg.JWT.Secret, cfg.JWT.TTL)
			},
			// TokenSigner 接口转换：*auth.Signer → service.TokenSigner
			// service 包不依赖 auth 包（依赖方向约束），由装配层负责把具体类型适配为接口
			func(s *auth.Signer) service.TokenSigner { return s },
			// AdminConfig：从 cfg 取出值类型，供 NewAuthService 使用
			func(cfg *config.Config) config.AdminConfig { return cfg.Admin },

			// Service 层
			service.NewPostService,
			service.NewAuthService,
			service.NewHealthService,

			// Controller 层
			controller.NewPostController,
			controller.NewAuthController,
			controller.NewHealthController,

			// HTTP Server
			server.New,
		),
		fx.WithLogger(func(log *zap.Logger) fxevent.Logger {
			return &fxevent.ZapLogger{Logger: log}
		}),
		// 触发 *http.Server 的构造（fx 仅在依赖被使用时才会创建）
		fx.Invoke(func(*http.Server) {}),
		// 启动时初始化管理员账户（users 表为空时从配置创建）
		// 同步执行：失败只记日志，不阻塞服务启动
		fx.Invoke(func(authSvc service.AuthService, logger *zap.Logger) {
			if err := authSvc.InitAdminIfNeeded(context.Background()); err != nil {
				logger.Error("init admin failed", zap.Error(err))
			}
		}),
	)

	// 监听中断信号，触发优雅关闭
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		// 超时由各组件的 OnStop hook 自行控制（见 server.go）
		_ = app.Stop(context.Background())
	}()

	if err := app.Start(context.Background()); err != nil {
		return err
	}

	<-app.Done()
	return app.Err()
}

func newLogger(env string) (*zap.Logger, error) {
	if env == "production" {
		return zap.NewProduction()
	}
	return zap.NewDevelopment()
}
