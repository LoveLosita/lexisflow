package service

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache 定义键值缓存的抽象接口。
//
// Get 约定：未命中时返回 ("", redis.Nil)，命中返回 (value, nil)，
// 其他错误返回 ("", err)。调用方通过 errors.Is(err, redis.Nil) 区分未命中与系统错误。
//
// 抽象为接口便于测试用 noopCache 替换，PostService 依赖接口（依赖倒置）。
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, key string) error
}

type redisCache struct {
	client *redis.Client
	ttl    time.Duration
}

// NewRedisCache 构造基于 *redis.Client 的 Cache 实现。
// ttl 为默认缓存过期时长，Set 时若传入 ttl<=0 则使用此默认值。
func NewRedisCache(client *redis.Client, ttl time.Duration) Cache {
	return &redisCache{client: client, ttl: ttl}
}

func (c *redisCache) Get(ctx context.Context, key string) (string, error) {
	return c.client.Get(ctx, key).Result()
}

func (c *redisCache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = c.ttl
	}
	return c.client.Set(ctx, key, value, ttl).Err()
}

func (c *redisCache) Del(ctx context.Context, key string) error {
	return c.client.Del(ctx, key).Err()
}

// noopCache 是 Cache 的空实现，用于测试或不启用缓存的场景。
// Get 永远返回未命中（redis.Nil），Set/Del 为空操作。
type noopCache struct{}

// NewNoopCache 构造一个空 Cache 实现。
func NewNoopCache() Cache {
	return &noopCache{}
}

func (c *noopCache) Get(_ context.Context, _ string) (string, error) {
	return "", redis.Nil
}

func (c *noopCache) Set(_ context.Context, _, _ string, _ time.Duration) error {
	return nil
}

func (c *noopCache) Del(_ context.Context, _ string) error {
	return nil
}
