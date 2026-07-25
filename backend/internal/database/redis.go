package database

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/LoveLosita/lexisflow/internal/config"
)

// NewRedis 构造 *redis.Client 并通过 fx.Lifecycle 管理生命周期。
//
// 启动时 Ping 一次以验证连接可用；失败则返回错误。
// OnStop 时关闭客户端，释放连接池。
func NewRedis(
	lc fx.Lifecycle,
	cfg *config.Config,
	logger *zap.Logger,
) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	logger.Info("redis connected",
		zap.String("addr", fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port)),
		zap.Int("db", cfg.Redis.DB),
	)

	lc.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			logger.Info("redis closing")
			return client.Close()
		},
	})

	return client, nil
}
