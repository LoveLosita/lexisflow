// Package model 内 hooks.go 定义 GORM After* 钩子，用于 DB 变更后自动失效缓存。
//
// 设计动机（owner 指示）：
// 业务层（service）每次写操作都手动调 Del 太繁琐，且易遗漏。改用 GORM 钩子做"监听器"，
// DB 变更后自动触发缓存失效，业务层零侵入。
//
// 失效策略：采用"按表全删"的粗粒度策略（KISS）：
//   - Post 变更 → 失效所有 post/tags/archive/search 相关缓存
//   - Tag/PostTag 变更 → 失效所有 tags/post-related/search 相关缓存
//   - SiteInfo 变更 → 失效 site-about + 所有 post 详情（author 注入自 site_info）
//   - Link 变更 → 失效 links
//
// 过度失效的代价由 singleflight 兜底（并发回源合并为一次 DB 查询），
// 博客是低频写场景，全删策略的实现简单性优于精细失效的命中率优化。
//
// 异步执行：钩子内 goroutine 异步调用失效，避免 Redis 延迟阻塞 DB 事务。
// Redis 故障时不影响写操作（降级容错）。短暂不一致由 singleflight + TTL 兜底。
//
// 依赖方向：model 包定义 CacheInvalidator 接口（不依赖 service），
// service 包实现接口（依赖 model）。全局变量模式借鉴 zap 全局 logger，
// 装配阶段设置一次，运行期只读，无并发问题。
package model

import (
	"context"

	"gorm.io/gorm"
)

// CacheInvalidator 定义 DB 变更后的缓存失效回调接口。
//
// 由 service 层实现，通过 SetCacheInvalidator 在装配阶段注入。
// 实现方负责具体的 Cache.Del / Cache.DeleteByPattern 调用，
// model 包不感知 Redis 或 Cache 接口（依赖倒置）。
type CacheInvalidator interface {
	// InvalidateOnPostChange 失效文章变更影响的所有缓存。
	// 覆盖 Post Create/Update/Delete 场景。
	InvalidateOnPostChange(ctx context.Context)

	// InvalidateOnTagChange 失效标签变更影响的所有缓存。
	// 覆盖 Tag Create/Update/Delete + PostTag Create/Delete 场景。
	InvalidateOnTagChange(ctx context.Context)

	// InvalidateOnSiteInfoChange 失效站点信息变更影响的所有缓存。
	// 覆盖 SiteInfo Update 场景（author 注入自 site_info，需全量失效文章详情）。
	InvalidateOnSiteInfoChange(ctx context.Context)

	// InvalidateOnLinkChange 失效友链变更影响的所有缓存。
	// 覆盖 Link Create/Delete 场景。
	InvalidateOnLinkChange(ctx context.Context)
}

// globalCacheInvalidator 是装配阶段注入的全局失效器。
// nil 表示禁用自动失效（测试场景或未启用缓存时）。
// 装配阶段一次性写入，运行期只读，无需加锁。
var globalCacheInvalidator CacheInvalidator

// SetCacheInvalidator 在装配阶段注入 CacheInvalidator 实现。
// 由 app.go 调用，传入 service 层的 adapter（包装 Cache 接口）。
// 传 nil 可禁用自动失效（测试场景用）。
func SetCacheInvalidator(inv CacheInvalidator) {
	globalCacheInvalidator = inv
}

// =============================================================================
// GORM After* 钩子：DB 变更后自动触发缓存失效
//
// 钩子内 goroutine 异步执行失效，避免 Redis 延迟阻塞 DB 事务。
// 用 context.Background() 避免请求 context 取消导致失效中断。
// =============================================================================

// Post 钩子：Create/Update/Delete 后失效文章相关缓存。
//
// 任何字段变更（含 updated_at 自动刷新）都触发，确保缓存一致。
// 事务回滚时钩子已触发，缓存被删但数据未变——可接受（下次读重建，singleflight 兜底）。
func (Post) AfterCreate(tx *gorm.DB) error {
	invalidateAsyncPost()
	return nil
}

func (Post) AfterUpdate(tx *gorm.DB) error {
	invalidateAsyncPost()
	return nil
}

func (Post) AfterDelete(tx *gorm.DB) error {
	invalidateAsyncPost()
	return nil
}

func invalidateAsyncPost() {
	if globalCacheInvalidator == nil {
		return
	}
	go globalCacheInvalidator.InvalidateOnPostChange(context.Background())
}

// Tag 钩子：Create/Update/Delete 后失效标签相关缓存。
func (Tag) AfterCreate(tx *gorm.DB) error {
	invalidateAsyncTag()
	return nil
}

func (Tag) AfterUpdate(tx *gorm.DB) error {
	invalidateAsyncTag()
	return nil
}

func (Tag) AfterDelete(tx *gorm.DB) error {
	invalidateAsyncTag()
	return nil
}

// PostTag 钩子：Create/Delete 后失效标签相关缓存。
// 覆盖 SyncPostTags 场景（先删旧关联再插新关联，会触发 AfterDelete + AfterCreate）。
// AfterCreate/AfterDelete 各触发一次失效，重复失效是幂等的（Del 同一 key 多次无副作用）。
func (PostTag) AfterCreate(tx *gorm.DB) error {
	invalidateAsyncTag()
	return nil
}

func (PostTag) AfterDelete(tx *gorm.DB) error {
	invalidateAsyncTag()
	return nil
}

func invalidateAsyncTag() {
	if globalCacheInvalidator == nil {
		return
	}
	go globalCacheInvalidator.InvalidateOnTagChange(context.Background())
}

// SiteInfo 钩子：Update 后失效关于页 + 所有文章详情（author 注入自 site_info）。
// SiteInfo 是单行表，只有 Update 场景，无 Create/Delete。
func (SiteInfo) AfterUpdate(tx *gorm.DB) error {
	if globalCacheInvalidator == nil {
		return nil
	}
	go globalCacheInvalidator.InvalidateOnSiteInfoChange(context.Background())
	return nil
}

// Link 钩子：Create/Delete 后失效友链列表。
func (Link) AfterCreate(tx *gorm.DB) error {
	invalidateAsyncLink()
	return nil
}

func (Link) AfterDelete(tx *gorm.DB) error {
	invalidateAsyncLink()
	return nil
}

func invalidateAsyncLink() {
	if globalCacheInvalidator == nil {
		return
	}
	go globalCacheInvalidator.InvalidateOnLinkChange(context.Background())
}
