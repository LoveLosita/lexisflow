package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

// cacheLoader 封装 cache-aside + singleflight 的通用回源逻辑。
// 各 service 注入 *cacheLoader，GetXxx 方法内部调用 GetOrLoad，
// load 闭包负责查 DB + 构造响应 DTO + 序列化为 string。
type cacheLoader struct {
	group singleflight.Group
	cache Cache
}

// NewCacheLoader 构造一个 *cacheLoader，供 fx 装配阶段注入需要外部 loader 的 service
// （如 TagService / SearchService）。
//
// *cacheLoader 类型本身包内私有，但 fx 按反射类型匹配注入，不要求类型公开；
// 构造函数公开即可让 app 包通过 fx.Provide(service.NewCacheLoader) 注册。
// PostService / SiteInfoService / LinkService 内部也复用此构造函数。
func NewCacheLoader(cache Cache) *cacheLoader {
	return &cacheLoader{cache: cache}
}

// GetOrLoad 流程：
//  1. 查缓存，命中则返回
//  2. 未命中 → singleflight.Do(key, load) → 写缓存 → 返回
//  3. load 函数由调用方提供，负责查 DB 并返回需要缓存的 value（已序列化为 string）
//  4. Redis 故障（Cache.Get 返回非 redis.Nil 错误）→ 降级走 singleflight + load，但不写缓存
//  5. load 失败 → 返回错误（所有等待 goroutine 都收到错误）
func (l *cacheLoader) GetOrLoad(
	ctx context.Context,
	key string,
	ttl time.Duration,
	load func(ctx context.Context) (string, error),
) (string, error) {
	// 1. 查缓存
	val, err := l.cache.Get(ctx, key)
	if err == nil && val != "" {
		return val, nil
	}

	// Redis 故障（非 miss 的错误）时降级走 load 但不写缓存，避免反复写失败；
	// miss（redis.Nil）或空值时正常走 load + 写缓存。
	cacheDown := err != nil && !errors.Is(err, redis.Nil)

	// 2. 未命中/故障 → singleflight 合并回源
	// 降级路径也走 singleflight，防止 Redis 故障时 DB 被打爆
	v, loadErr, _ := l.group.Do(key, func() (interface{}, error) {
		return load(ctx)
	})
	if loadErr != nil {
		return "", loadErr
	}
	val = v.(string)

	// 3. 写缓存：仅当缓存可用且 load 返回非空值时
	// 写失败不影响返回（沿用现有 post_service.go 的静默忽略模式）
	if !cacheDown && val != "" {
		_ = l.cache.Set(ctx, key, val, ttl)
	}
	return val, nil
}

// =============================================================================
// 缓存 key 构造函数，统一前缀 lexisflow:
// 前缀隔离避免与其他应用冲突（Redis DB 可能共享）。
// =============================================================================

// postKey 构造文章详情缓存 key。
func postKey(slug string) string { return "lexisflow:post:slug:" + slug }

// postRelatedKey 构造相关文章缓存 key，limit 拼入 key。
func postRelatedKey(slug string, limit int) string {
	return fmt.Sprintf("lexisflow:post:slug:%s:related:limit%d", slug, limit)
}

// archiveKey 构造归档缓存 key（单 key，不分页）。
func archiveKey() string { return "lexisflow:archive" }

// tagsCloudKey 构造标签云缓存 key（单 key）。
func tagsCloudKey() string { return "lexisflow:tags:cloud" }

// tagDetailKey 构造标签详情缓存 key。
func tagDetailKey(slug string) string { return "lexisflow:tags:slug:" + slug }

// tagPostsKey 构造标签下文章列表缓存 key，分页参数拼入 key。
func tagPostsKey(slug string, page, pageSize int) string {
	return fmt.Sprintf("lexisflow:tags:slug:%s:posts:p%d:s%d", slug, page, pageSize)
}

// siteAboutKey 构造关于页缓存 key（单 key）。
func siteAboutKey() string { return "lexisflow:site:about" }

// linksKey 构造友链缓存 key（单 key）。
func linksKey() string { return "lexisflow:links" }

// searchPopularKey 构造热门搜索词缓存 key（单 key）。
func searchPopularKey() string { return "lexisflow:search:popular" }

// =============================================================================
// 缓存 key 通配 pattern（用于 DeleteByPattern，SCAN + DEL）
// =============================================================================

// postRelatedPattern 匹配指定 slug 的所有相关文章缓存 key。
func postRelatedPattern(slug string) string {
	return "lexisflow:post:slug:" + slug + ":related:*"
}

// tagPostsPattern 匹配指定标签的所有分页文章列表缓存 key。
func tagPostsPattern(slug string) string {
	return "lexisflow:tags:slug:" + slug + ":posts:*"
}

// allPostDetailPattern 匹配所有文章详情缓存 key。
// site_info 更新时 author 字段变化，需全量失效文章详情缓存。
func allPostDetailPattern() string { return "lexisflow:post:slug:*" }

// allPostRelatedPattern 匹配所有相关文章缓存 key。
// 标签变更时相关文章排序变化，需全量失效相关文章缓存（成本可接受）。
func allPostRelatedPattern() string { return "lexisflow:post:slug:*:related:*" }

// allTagRelatedPattern 匹配所有标签相关缓存 key（detail + posts 分页变体）。
// GORM 钩子全删策略用：Tag/PostTag 变更时一次性清掉所有标签详情与标签下文章列表缓存。
// 注意：lexisflow:tags:cloud 不在此 pattern 范围内（单独 Del）。
func allTagRelatedPattern() string { return "lexisflow:tags:slug:*" }
