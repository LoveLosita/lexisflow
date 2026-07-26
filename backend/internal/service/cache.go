package service

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LoveLosita/lexisflow/internal/model"
)

// Cache 定义键值缓存的抽象接口。
//
// Get 约定：未命中时返回 ("", redis.Nil)，命中返回 (value, nil)，
// 其他错误返回 ("", err)。调用方通过 errors.Is(err, redis.Nil) 区分未命中与系统错误。
//
// 抽象为接口便于测试用 noopCache 替换，PostService 依赖接口（依赖倒置）。
//
// DeleteByPattern 用 SCAN + DEL 删除匹配 pattern 的所有 key（pattern 为 Redis glob 风格，
// 如 lexisflow:tags:slug:go:posts:*），用于失效链路中的通配删除，不用 KEYS 避免阻塞 Redis。
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, key string) error
	DeleteByPattern(ctx context.Context, pattern string) error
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

// DeleteByPattern 用 SCAN 迭代匹配 pattern 的 key，再批量 DEL。
// 不用 KEYS（会阻塞 Redis），SCAN 以 count=100 增量迭代，对线上无阻塞。
func (c *redisCache) DeleteByPattern(ctx context.Context, pattern string) error {
	iter := c.client.Scan(ctx, 0, pattern, 100).Iterator()
	var keys []string
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(keys) > 0 {
		return c.client.Del(ctx, keys...).Err()
	}
	return nil
}

// noopCache 是 Cache 的空实现，用于测试或不启用缓存的场景。
// Get 永远返回未命中（redis.Nil），Set/Del/DeleteByPattern 为空操作。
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

func (c *noopCache) DeleteByPattern(_ context.Context, _ string) error {
	return nil
}

// =============================================================================
// CacheInvalidator 适配器：把 Cache 接口适配为 model.CacheInvalidator
// =============================================================================

// cacheInvalidatorAdapter 把 Cache 接口适配为 model.CacheInvalidator。
//
// 实现 GORM 钩子触发的"按表全删"策略：
//   - Post 变更 → 失效 post:slug:*（含 related）+ archive + tags:slug:* + tags:cloud + search:popular
//   - Tag/PostTag 变更 → 失效 tags:slug:* + tags:cloud + post:slug:*:related:* + search:popular
//   - SiteInfo 变更 → 失效 site:about + post:slug:*（author 注入）
//   - Link 变更 → 失效 links
//
// 所有 Del / DeleteByPattern 失败均静默忽略（沿用现有 service 层静默模式），
// Redis 故障不影响业务可用性，TTL 兜底数据漂移。
//
// 由 app.go 装配阶段调用 NewCacheInvalidator 构造，并通过 model.SetCacheInvalidator 注入。
type cacheInvalidatorAdapter struct {
	cache Cache
}

// NewCacheInvalidator 构造一个 model.CacheInvalidator 实现，包装给定 Cache。
// 返回 model.CacheInvalidator 接口类型，由 app.go 注入到 model 包。
func NewCacheInvalidator(cache Cache) model.CacheInvalidator {
	return &cacheInvalidatorAdapter{cache: cache}
}

// InvalidateOnPostChange 失效文章变更影响的所有缓存。
//
// Post 变更可能影响：文章详情、相关文章、归档、标签 count、标签云、热门搜索词。
// 采用全删策略（KISS）：不区分 old/new slug，直接 DeleteByPattern 清掉所有 post 相关 key。
// allPostDetailPattern（lexisflow:post:slug:*）会匹配 detail key 与 related key
// （related key 形如 lexisflow:post:slug:xxx:related:limit5，是 post:slug:* 的子集）。
func (a *cacheInvalidatorAdapter) InvalidateOnPostChange(ctx context.Context) {
	_ = a.cache.DeleteByPattern(ctx, allPostDetailPattern()) // 覆盖详情 + related
	_ = a.cache.Del(ctx, archiveKey())
	_ = a.cache.DeleteByPattern(ctx, allTagRelatedPattern()) // 覆盖标签详情 + 标签下文章列表
	_ = a.cache.Del(ctx, tagsCloudKey())
	_ = a.cache.Del(ctx, searchPopularKey())
}

// InvalidateOnTagChange 失效标签变更影响的所有缓存。
//
// Tag/PostTag 变更可能影响：标签云、标签详情、标签下文章列表、相关文章排序、热门搜索词。
// 相关文章按共享标签数排序，标签变了所有相关文章缓存都需失效（全清，成本可接受）。
func (a *cacheInvalidatorAdapter) InvalidateOnTagChange(ctx context.Context) {
	_ = a.cache.Del(ctx, tagsCloudKey())
	_ = a.cache.DeleteByPattern(ctx, allTagRelatedPattern())
	_ = a.cache.DeleteByPattern(ctx, allPostRelatedPattern())
	_ = a.cache.Del(ctx, searchPopularKey())
}

// InvalidateOnSiteInfoChange 失效站点信息变更影响的所有缓存。
//
// SiteInfo 变更影响：关于页内容、所有文章详情的 author 字段（author 注入自 site_info）。
// 全量失效文章详情缓存，下次读时重建并注入新 author。
func (a *cacheInvalidatorAdapter) InvalidateOnSiteInfoChange(ctx context.Context) {
	_ = a.cache.Del(ctx, siteAboutKey())
	_ = a.cache.DeleteByPattern(ctx, allPostDetailPattern())
}

// InvalidateOnLinkChange 失效友链变更影响的所有缓存。
// Link 变更只影响友链列表，单 key 失效。
func (a *cacheInvalidatorAdapter) InvalidateOnLinkChange(ctx context.Context) {
	_ = a.cache.Del(ctx, linksKey())
}
