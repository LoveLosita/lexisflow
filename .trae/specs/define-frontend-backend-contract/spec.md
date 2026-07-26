# 前后端对接契约 Spec

> change-id: `define-frontend-backend-contract`
> 阶段：基于 13 个 HTML 原型，定义前端与后端的对接契约（`blog-core-backend` 的增量）
> 主体：后端扩展（详细，owner 重点把关） + 前端实现（粗粒度，还原原型即可）

## Why

前端 13 个 HTML 原型已封版（位于 `frontend/prototype/lexisflow-prototype/pages/`），`blog-core-backend` 后端骨架已实现文章 CRUD + JWT 认证 + Markdown 预渲染 + Redis 缓存。但原型揭示的数据需求远超现有后端能力：标签体系、归档、搜索、媒体库、仪表盘统计、关于页、友链、相关文章、TOC/阅读时间等增强字段均未覆盖。本 spec 定义前端 13 个页面与后端的完整对接契约，明确每个页面的路由、调用的 API（标注现有/新增）、字段需求、交互行为，以及需要新增的数据模型与 API，为后续前端实现与后端扩展提供单一事实源。对齐完毕后前后端同时开工。

## What Changes

### 新增能力（后端需扩展）

- **标签体系**：`tags` 表 + `post_tags` 关联表；公开 API（标签云、标签详情、标签下文章）；管理 API（标签列表用于编辑器补全）；文章接口扩展 tags 字段
- **归档接口**：按年份分组的精简文章列表
- **搜索接口**：关键字搜索（含高亮片段）+ 热门搜索词
- **媒体库**：`media` 表；上传/列表/删除 API；公开访问 URL
- **关于页**：`site_info` 表（博主信息、社交链接、内容段落）；公开 API
- **友链**：`links` 表；公开 API
- **仪表盘统计**：聚合统计 API（文章总数、已发布、草稿、本月新增、趋势）
- **相关文章**：按标签关联的推荐接口
- **文章详情增强字段**：TOC（从 markdown 提取）、read_time（计算）、author（博主信息）
- **列表轻量 DTO**：公开/管理列表接口不再返回 `content_markdown` / `content_html`，仅返回卡片所需字段

### MODIFIED 现有能力

- `GET /api/posts` 响应改为轻量 DTO（去掉 content_markdown/content_html），增加 `tags` 数组、`read_time` 字段；查询参数增加 `sort`（`recent` 默认 / `popular`）、`tag`（按 tag slug 筛选）
- `GET /api/posts/:slug` 响应增加 `toc`、`read_time`、`author`、`tags` 字段
- `GET /api/admin/posts` 增加 `q`、`tag` 查询参数；响应改为轻量 DTO，增加 `tags` 字段
- `POST/PUT /api/admin/posts` 请求体支持 `tags` 字段（标签名称数组）
- `GET /api/admin/posts/:id` 响应增加 `tags` 字段（保留全字段，编辑器回填需要 content_markdown）

### 不做（YAGNI）

- 评论系统
- 多用户/多角色（仍单管理员）
- 全文搜索引擎（Elasticsearch/Meilisearch），搜索用 MySQL LIKE + 简单高亮
- 富文本编辑器（沿用 Markdown）
- 订阅/通知/邮件
- 阅读量统计（暂不做，热门文章用"最近发布"近似）
- 标签管理后台独立页面（admin-posts 已支持按标签筛选；标签在编辑器内联管理）
- 友链管理后台（通过迁移/SQL 维护）
- 关于页后台编辑（通过迁移/SQL 维护 site_info）

### **BREAKING** 改动

- `GET /api/posts` 与 `GET /api/admin/posts` 列表响应不再返回 `content_markdown` / `content_html`（前端列表场景本就不需要；详情接口仍返回全字段）
- `GET /api/posts` 与 `GET /api/posts/:slug` 响应字段扩展（新增 tags/read_time/toc/author，旧字段保留）
- `GET /api/admin/posts` 查询参数扩展（新增 q/tag/sort，向后兼容，旧参数仍可用）

## Impact

- **Affected specs**: `blog-core-backend`（数据模型与 API 扩展，本 spec 是其增量）
- **Affected code**:
  - `backend/internal/model/`：新增 `tag.go`、`post_tag.go`、`media.go`、`link.go`、`site_info.go`；扩展 `post.go`（ReadTime、Toc 字段）
  - `backend/internal/repository/`：新增 `tag_repo.go`、`media_repo.go`、`link_repo.go`、`site_info_repo.go`
  - `backend/internal/service/`：新增 `tag_service.go`、`media_service.go`、`stats_service.go`、`search_service.go`、`site_service.go`；扩展 `post_service.go`
  - `backend/internal/controller/`：新增 `tag_controller.go`、`media_controller.go`、`site_controller.go`、`stats_controller.go`、`search_controller.go`；扩展 `post_controller.go`（新增轻量列表 DTO）
  - `backend/internal/router/`：扩展路由（注意避免与 `:slug` 路径参数冲突）
  - `backend/migrations/`：新增 `000002_tags.up.sql`、`000003_media_links_siteinfo.up.sql`、`000004_posts_enhance.up.sql`
  - `backend/config/`：新增媒体存储路径配置项
  - `frontend/src/`：13 个页面按契约对接，本 spec 不展开前端实现细节

## 路由设计约束（gin wildcard 冲突规避）

gin 的 radix tree 路由器不允许同一路径位置既有路径参数（`:slug`）又有静态段。已注册 `GET /api/posts/:slug` 后，再注册 `GET /api/posts/archive` / `GET /api/posts/search` / `GET /api/posts/popular` 会 panic。

因此本 spec 的路由约定：

- `:slug` 类路由只挂在 `/api/posts/:slug` 与 `/api/posts/:slug/related`（子路径不冲突）
- 归档、搜索、热门文章等静态段路由挂到独立路径：`/api/archive`、`/api/search`、`/api/search/popular`
- 热门文章复用 `GET /api/posts?sort=popular`（加 sort 查询参数，不新增路径）

## 缓存策略（读多写少场景优化）

### 设计原则

博客是典型读多写少场景：访客浏览文章、刷首页、看标签云都是高频读，但文章发布/编辑、标签管理、关于页修改都是低频写。缓存策略围绕这一特征设计：

1. **Cache-Aside（旁路缓存）**：读时先查缓存，未命中查 DB 后写缓存；写时主动**删**缓存（不更新缓存，避免写放大与一致性问题）
2. **GORM 钩子自动失效（主策略）**：在 `model.Post` / `Tag` / `PostTag` / `SiteInfo` / `Link` 上注册 `AfterCreate` / `AfterUpdate` / `AfterDelete` 钩子，DB 变更后异步触发缓存失效。**service 层零侵入**，业务代码无需手动调用 `Del`，新增写操作也自动覆盖
3. **singleflight 防击穿**：缓存失效瞬间，并发回源请求由 `golang.org/x/sync/singleflight` 合并为一次 DB 查询，防止突发流量打爆 MySQL
4. **长 TTL 仅作兜底**：所有缓存 key 设置 7 天 TTL。**平时文章只要更新，钩子就立即删缓存，TTL 用不到**；只有长期不更新文章时 TTL 才生效自动清理。即便钩子 Del 失败或数据漂移，TTL 也能兜底，且 singleflight 保证兜底回源不会打爆 DB
5. **降级容错**：Redis 故障时降级直查 DB，不影响业务可用性（沿用 `blog-core-backend` 现有模式）

### GORM 钩子失效机制

业务层与缓存解耦的关键设计：service 层只管写 DB，缓存失效由 GORM 钩子在 DB 写完成后自动触发。

**实现位置**：`backend/internal/model/hooks.go`

```go
// CacheInvalidator 定义 DB 变更后的缓存失效回调接口。
// 由 service.cacheInvalidatorAdapter 实现，在 fx 装配阶段通过 model.SetCacheInvalidator 注入。
type CacheInvalidator interface {
    InvalidateOnPostChange(ctx context.Context)
    InvalidateOnTagChange(ctx context.Context)
    InvalidateOnSiteInfoChange(ctx context.Context)
    InvalidateOnLinkChange(ctx context.Context)
}

// 每个模型注册 After* 钩子，异步调用对应失效方法（避免阻塞 DB 事务）。
// 示例：Post 钩子
func (Post) AfterCreate(tx *gorm.DB) error { invalidateAsyncPost(); return nil }
func (Post) AfterUpdate(tx *gorm.DB) error { invalidateAsyncPost(); return nil }
func (Post) AfterDelete(tx *gorm.DB) error { invalidateAsyncPost(); return nil }

// 异步触发，DB 事务不阻塞
func invalidateAsyncPost() {
    if globalCacheInvalidator == nil { return }
    go globalCacheInvalidator.InvalidateOnPostChange(context.Background())
}
```

**装配阶段注入**（`backend/internal/app/app.go`）：

```go
// 注入 GORM 钩子用的 CacheInvalidator（DB 变更自动失效缓存）
fx.Invoke(func(cache service.Cache) {
    model.SetCacheInvalidator(service.NewCacheInvalidator(cache))
}),
```

**失效粒度策略（粗粒度全删，KISS）**：

钩子触发后采用"按表全删"策略，不区分 old/new slug、不区分具体受影响的 tag，直接 `DeleteByPattern` 清掉该表影响的所有 key。理由：

1. 博客数据量小，全删成本可接受
2. 精细化失效需在 service 层记录 old/new 值，违反"业务与缓存解耦"的设计目标
3. singleflight 兜底后，全删导致的首次读重建代价被合并回源吸收
4. 即便全删有遗漏，7 天 TTL 兜底

### 缓存对象清单

| 接口 | 缓存 key | TTL | 失效触发（GORM 钩子） | 说明 |
|------|---------|-----|---------|------|
| `GET /api/posts/:slug` | `lexisflow:post:slug:{slug}` | 7d | `Post` AfterCreate/Update/Delete + `PostTag` After*（author 注入还受 SiteInfo 影响） | 缓存**完整响应 DTO**（含 toc/read_time/author/tags），不是 model.Post |
| `GET /api/posts/:slug/related` | `lexisflow:post:slug:{slug}:related:limit{n}` | 7d | `Post` After* + `PostTag` After*（按共享标签排序，标签变即全失效） | limit 参数拼入 key |
| `GET /api/archive` | `lexisflow:archive` | 7d | `Post` AfterCreate/Update/Delete | 单 key，不分页 |
| `GET /api/tags` | `lexisflow:tags:cloud` | 7d | `Post` After* + `Tag`/`PostTag` After* | 单 key |
| `GET /api/tags/:slug` | `lexisflow:tags:slug:{slug}` | 7d | `Post` After* + `Tag`/`PostTag` After* | 标签详情 |
| `GET /api/tags/:slug/posts` | `lexisflow:tags:slug:{slug}:posts:p{page}:s{page_size}` | 7d | `Post` After* + `Tag`/`PostTag` After* | 分页参数拼入 key |
| `GET /api/site/about` | `lexisflow:site:about` | 7d | `SiteInfo` AfterUpdate | 单 key |
| `GET /api/links` | `lexisflow:links` | 7d | `Link` AfterCreate/Update/Delete | 单 key |
| `GET /api/search/popular` | `lexisflow:search:popular` | 7d | `Post` After* + `Tag`/`PostTag` After*（暂用标签名近似） | 单 key |

**不缓存**的接口：

- `GET /api/posts`（列表）：分页参数组合多，命中率低；首页第一页可考虑后续优化（YAGNI，暂不做）
- `GET /api/search`：高频变化、参数组合多
- 所有 `/api/admin/*` 管理接口：写多读少、实时性要求
- `GET /api/media/:id`：走 HTTP 缓存（`Cache-Control: public, max-age=31536000`），不走 Redis
- `GET /api/health`：实时性要求

### 缓存 value 结构

文章详情缓存的 value 必须是**完整响应 DTO**（含 toc/read_time/author/tags），而不是 `model.Post`。这与 `blog-core-backend` 现有实现不同——现有实现缓存 `model.Post` JSON，新 spec 详情响应新增了 author（来自 site_info 联表）与 tags（来自 post_tags 联表）字段，若仍缓存 model.Post 会丢失这些字段。

实现方式：service 层构造完整响应 DTO（含 author/tags/toc/read_time）后，序列化为 JSON 存入缓存；命中时反序列化为响应 DTO 直接返回。

### 失效链路矩阵（GORM 钩子触发）

钩子由 GORM 在 DB 写完成后自动调用，service 层不感知。失效采用"按表全删"粗粒度策略：

| 触发钩子 | 失效范围（service.cacheInvalidatorAdapter 实现） |
|---------|----------------------------------------------|
| `Post` AfterCreate/Update/Delete | `DeleteByPattern(post:slug:*)`（覆盖详情 + related）+ `Del(archive)` + `DeleteByPattern(tags:slug:*)`（覆盖标签详情 + 标签下文章列表）+ `Del(tags:cloud)` + `Del(search:popular)` |
| `Tag` / `PostTag` AfterCreate/Update/Delete | `Del(tags:cloud)` + `DeleteByPattern(tags:slug:*)` + `DeleteByPattern(post:slug:*:related:*)` + `Del(search:popular)` |
| `SiteInfo` AfterUpdate | `Del(site:about)` + `DeleteByPattern(post:slug:*)`（author 注入自 site_info，全量失效文章详情） |
| `Link` AfterCreate/Update/Delete | `Del(links)` |
| `Media` 增删 | 无 Redis 缓存失效（媒体走 HTTP 缓存） |

**异步触发**：钩子内 `go globalCacheInvalidator.InvalidateOnXxxChange(context.Background())`，不阻塞 DB 事务。

**通配删除**：`DeleteByPattern` 用 Redis SCAN + DEL 实现（不用 KEYS 避免阻塞），封装在 `Cache.DeleteByPattern(ctx, pattern string)` 方法。

**Del 失败静默**：所有 Del / DeleteByPattern 失败均静默忽略，Redis 故障不影响业务可用性，7 天 TTL 兜底数据漂移。

### singleflight 实现

所有缓存查询的 DB 回源路径用 `golang.org/x/sync/singleflight` 包裹：

- singleflight key = 缓存 key
- 同一缓存 key 的并发回源合并为一次 DB 查询
- 查询结果广播给所有等待的 goroutine
- 失败时所有等待者都收到错误（降级由调用方处理）

实现位置：service 层（PostService、TagService 等）的 GetXxx 方法内部。封装为通用 helper：

```go
// cacheLoader 封装 cache-aside + singleflight 的通用回源逻辑。
type cacheLoader struct {
    group singleflight.Group
    cache Cache
}

// GetOrLoad 流程：查缓存 → 未命中 singleflight.Do(key, load) → 写缓存 → 返回
// load 函数由调用方提供，负责查 DB 并返回需要缓存的 value（已序列化为 string）。
func (l *cacheLoader) GetOrLoad(
    ctx context.Context,
    key string,
    ttl time.Duration,
    load func(ctx context.Context) (string, error),
) (string, error)
```

各 service 注入 `*cacheLoader`，GetXxx 方法内部调用 `GetOrLoad`，load 闭包负责查 DB + 联表构造响应 DTO + 序列化。

### 降级策略

Redis 故障时的行为（沿用现有 `blog-core-backend` 的模式）：

- `Cache.Get` 返回非 `redis.Nil` 错误 → 视为缓存故障，降级查 DB
- `Cache.Set` / `Cache.Del` 失败 → 记录日志，不影响业务响应
- singleflight 仍生效，防止 Redis 故障时 DB 被打爆

### key 命名规范

统一前缀 `lexisflow:`，避免与其他应用冲突（Redis DB 可能共享）：

- `lexisflow:post:slug:{slug}` — 文章详情
- `lexisflow:post:slug:{slug}:related:limit{n}` — 相关文章
- `lexisflow:archive` — 归档
- `lexisflow:tags:cloud` — 标签云
- `lexisflow:tags:slug:{slug}` — 标签详情
- `lexisflow:tags:slug:{slug}:posts:p{page}:s{page_size}` — 标签下文章列表
- `lexisflow:site:about` — 关于页
- `lexisflow:links` — 友链
- `lexisflow:search:popular` — 热门搜索词

> 现有 `blog-core-backend` 的 key 是 `post:slug:{slug}`（无前缀），本 spec 升级为带 `lexisflow:` 前缀。部署时一次性清理旧 key（量小，FLUSHDB 或手动 DEL 即可，博客未上线无数据风险）。

## 页面路由总览

| # | 页面 | 前端路由 | 鉴权 | 原型文件 |
|---|------|---------|------|---------|
| 1 | 首页（双栏侧边栏版） | `/` | 无 | home-with-sidebar.html |
| 2 | 文章详情（增强版） | `/posts/:slug` | 无 | post-detail-enhanced.html |
| 3 | 归档 | `/archive` | 无 | archive.html |
| 4 | 标签云 | `/tags` | 无 | tags.html |
| 5 | 标签详情 | `/tags/:slug` | 无 | tag-detail.html |
| 6 | 搜索 | `/search` | 无 | search.html |
| 7 | 关于 | `/about` | 无 | about.html |
| 8 | 404 | `*`（兜底） | 无 | 404.html |
| 9 | 登录 | `/login` | 无 | login.html |
| 10 | 后台仪表盘 | `/admin` | JWT | admin-dashboard.html |
| 11 | 后台文章管理 | `/admin/posts` | JWT | admin-posts.html |
| 12 | 后台编辑器 | `/admin/posts/new`、`/admin/posts/:id/edit` | JWT | admin-editor.html |
| 13 | 后台媒体库 | `/admin/media` | JWT | admin-media.html |

## API 契约总览

### 公开 API（无需鉴权）

| 方法 | 路径 | 用途 | 状态 |
|------|------|------|------|
| GET | `/api/posts` | 已发布文章列表（分页，支持 sort/tag 筛选） | 现有（扩展参数+轻量 DTO+tags/read_time） |
| GET | `/api/posts/:slug` | 文章详情（走缓存，缓存完整响应 DTO） | 现有（扩展 toc/read_time/author/tags + 缓存 value 升级） |
| GET | `/api/posts/:slug/related` | 相关文章 | 新增 |
| GET | `/api/archive` | 按年份归档 | 新增 |
| GET | `/api/search?q=` | 搜索文章 | 新增 |
| GET | `/api/search/popular` | 热门搜索词 | 新增 |
| GET | `/api/tags` | 标签云 | 新增 |
| GET | `/api/tags/:slug` | 标签详情 | 新增 |
| GET | `/api/tags/:slug/posts` | 标签下文章（分页） | 新增 |
| GET | `/api/links` | 友链列表 | 新增 |
| GET | `/api/site/about` | 关于页内容 | 新增 |
| GET | `/api/media/:id` | 媒体文件公开访问 | 新增 |
| POST | `/api/auth/login` | 登录 | 现有 |
| GET | `/api/health` | 健康检查 | 现有 |

### 管理 API（需 JWT）

| 方法 | 路径 | 用途 | 状态 |
|------|------|------|------|
| GET | `/api/admin/posts` | 文章列表（含草稿，支持 q/tag/status 筛选） | 现有（扩展参数+轻量 DTO+tags） |
| GET | `/api/admin/posts/:id` | 文章详情（含草稿，全字段） | 现有（扩展 tags） |
| POST | `/api/admin/posts` | 创建文章 | 现有（扩展 tags） |
| PUT | `/api/admin/posts/:id` | 更新文章 | 现有（扩展 tags） |
| DELETE | `/api/admin/posts/:id` | 删除文章 | 现有 |
| GET | `/api/admin/stats/overview` | 仪表盘统计 | 新增 |
| GET | `/api/admin/media` | 媒体列表（分页/搜索/排序） | 新增 |
| POST | `/api/admin/media` | 上传媒体 | 新增 |
| DELETE | `/api/admin/media/:id` | 删除媒体 | 新增 |
| GET | `/api/admin/tags` | 标签列表（编辑器自动补全用） | 新增 |

## 数据模型扩展

### `tags` 表（新增）

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `id` | BIGINT UNSIGNED | PK, AUTO_INCREMENT | |
| `name` | VARCHAR(50) | NOT NULL | 显示名 |
| `slug` | VARCHAR(50) | UNIQUE, NOT NULL | URL 友好标识 |
| `description` | VARCHAR(200) | NULL | 标签描述（tag-detail 页用） |
| `created_at` | DATETIME | NOT NULL | |
| `updated_at` | DATETIME | NOT NULL | |

索引：UNIQUE(`slug`)

### `post_tags` 关联表（新增）

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `post_id` | BIGINT UNSIGNED | PK, FK→posts(id) ON DELETE CASCADE | |
| `tag_id` | BIGINT UNSIGNED | PK, FK→tags(id) ON DELETE CASCADE | |
| `created_at` | DATETIME | NOT NULL | |

索引：PRIMARY(`post_id`, `tag_id`)、INDEX(`tag_id`, `post_id`)

### `media` 表（新增）

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `id` | BIGINT UNSIGNED | PK, AUTO_INCREMENT | |
| `filename` | VARCHAR(255) | NOT NULL | 存储文件名（UUID + 扩展名） |
| `original_name` | VARCHAR(255) | NOT NULL | 用户上传的原文件名 |
| `mime_type` | VARCHAR(100) | NOT NULL | |
| `size` | BIGINT UNSIGNED | NOT NULL | 字节 |
| `url` | VARCHAR(500) | NOT NULL | 公开访问 URL（`/api/media/:id`） |
| `width` | INT | NULL | 图片宽度（仅图片类型） |
| `height` | INT | NULL | 图片高度 |
| `uploaded_at` | DATETIME | NOT NULL | |

索引：INDEX(`uploaded_at` DESC)、INDEX(`original_name`)

### `links` 表（新增，友链）

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `id` | BIGINT UNSIGNED | PK, AUTO_INCREMENT | |
| `name` | VARCHAR(100) | NOT NULL | 站点名 |
| `url` | VARCHAR(500) | NOT NULL | |
| `description` | VARCHAR(200) | NULL | |
| `sort_order` | INT | NOT NULL DEFAULT 0 | 排序 |
| `created_at` | DATETIME | NOT NULL | |

索引：INDEX(`sort_order`)

### `site_info` 表（新增，单行表）

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `id` | TINYINT | PK, 固定=1 | 单行 |
| `author_name` | VARCHAR(50) | NOT NULL | 博主名 |
| `author_role` | VARCHAR(100) | NULL | 身份/职位 |
| `author_avatar` | VARCHAR(500) | NULL | 头像 URL |
| `author_bio` | TEXT | NULL | 多段简介（JSON 数组，如 `["第一段","第二段"]`） |
| `social_github` | VARCHAR(200) | NULL | |
| `social_twitter` | VARCHAR(200) | NULL | |
| `social_email` | VARCHAR(200) | NULL | |
| `about_sections` | TEXT | NULL | 关于页内容段落（JSON 数组，如 `[{"title":"技能栈","text":"..."}]`） |
| `updated_at` | DATETIME | NOT NULL | |

### `posts` 表扩展

新增字段：

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `read_time` | INT | NOT NULL DEFAULT 0 | 阅读时间（分钟） |
| `toc` | TEXT | NULL | 目录 JSON（提取自 markdown H1-H3） |

## 详细 API 定义

### 1. `GET /api/posts`（现有，扩展参数 + 轻量 DTO + tags/read_time）

**查询参数**：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | 1 | 页码 |
| `page_size` | int | 20 | 每页条数（最大 100） |
| `sort` | string | `recent` | 排序：`recent`（按 published_at 倒序，默认）/ `popular`（暂按最近发布近似） |
| `tag` | string | 无 | 按 tag slug 筛选 |

**响应**（轻量 DTO，不含 content_markdown/content_html）：

```json
{
  "data": [
    {
      "id": 1,
      "title": "用 Go 实现一个分布式锁",
      "slug": "implementing-distributed-lock-in-go",
      "summary": "从单机 sync.Mutex 到分布式锁的演进...",
      "status": "published",
      "published_at": "2026-07-20T10:00:00Z",
      "read_time": 8,
      "tags": [
        {"name": "Go", "slug": "go"},
        {"name": "分布式", "slug": "distributed"}
      ]
    }
  ],
  "pagination": {"page": 1, "page_size": 20, "total": 18}
}
```

**字段说明**：

- `summary: string` — 摘要，列表卡片用（与现有 Post.Summary 字段一致，保持向后兼容）
- `published_at: string (ISO 8601)` — 发布时间
- `read_time: number` — 阅读时间（分钟）
- `tags: Tag[]` — 文章标签数组，`Tag = {name: string, slug: string}`

**页面消费**：首页文章卡片、归档页文章项（归档接口单独提供，但字段结构一致）、标签详情文章列表、搜索结果、404 页热门文章（sort=popular）

### 2. `GET /api/posts/:slug`（现有，扩展字段）

**响应**（全字段 + 新增字段）：

```json
{
  "id": 1,
  "title": "用 Go 实现一个分布式锁",
  "slug": "implementing-distributed-lock-in-go",
  "summary": "...",
  "content_html": "<h1>...</h1>...",
  "content_markdown": "# ...",
  "status": "published",
  "published_at": "2026-07-20T10:00:00Z",
  "updated_at": "2026-07-20T14:32:00Z",
  "read_time": 8,
  "toc": [
    {"id": "why-distributed-lock", "text": "为什么需要分布式锁", "level": 2},
    {"id": "selection", "text": "选型对比", "level": 2}
  ],
  "author": {
    "name": "losita",
    "role": "后端工程师",
    "avatar": "/uploads/avatar.jpg",
    "bio": ["第一段简介...", "第二段简介..."],
    "social": {
      "github": "https://github.com/losita",
      "twitter": "",
      "email": "hi@lexisflow.dev"
    }
  },
  "tags": [
    {"name": "Go", "slug": "go"}
  ]
}
```

**新增字段**：

- `toc: TocItem[]` — 目录，`TocItem = {id: string, text: string, level: number}`，level 取 1/2/3
- `read_time: number` — 阅读时间（分钟）
- `author: Author` — 博主信息（来自 site_info 表）

**页面消费**：文章详情页

### 3. `GET /api/posts/:slug/related`（新增）

**查询参数**：`limit`（int，默认 5，最大 20）

**响应**：

```json
{
  "data": [
    {
      "title": "etcd raft 实现精读",
      "slug": "etcd-raft-internals",
      "summary": "...",
      "published_at": "2026-07-22T10:00:00Z",
      "read_time": 12,
      "tags": [{"name": "Go", "slug": "go"}]
    }
  ]
}
```

**说明**：按共享标签数量排序的相关文章（排除自身），仅返回精简字段。无标签时回退到最近发布。响应不带分页（limit 即上限）。

**页面消费**：文章详情页"相关文章"区

### 4. `GET /api/archive`（新增）

**响应**：

```json
{
  "data": [
    {
      "year": 2026,
      "post_count": 18,
      "posts": [
        {
          "slug": "implementing-distributed-lock-in-go",
          "title": "用 Go 实现一个分布式锁",
          "summary": "...",
          "published_at": "2026-07-20T10:00:00Z",
          "read_time": 8,
          "tags": [{"name": "Go", "slug": "go"}]
        }
      ]
    }
  ]
}
```

**说明**：按年份分组，年份倒序；每年内文章按 published_at 倒序。文章字段精简（无 content）。不分页（归档页一次性展示所有年份，文章量级可控）。

**页面消费**：归档页

### 5. `GET /api/search`（新增）

**查询参数**：

| 参数 | 类型 | 默认 | 必填 | 说明 |
|------|------|------|------|------|
| `q` | string | 无 | 是 | 关键字（空字符串返回 400） |
| `page` | int | 1 | 否 | |
| `page_size` | int | 20 | 否 | |

**响应**：

```json
{
  "data": [
    {
      "title": "用 Go 实现一个<em>分布式</em>锁",
      "slug": "implementing-distributed-lock-in-go",
      "summary": "从单机 sync.Mutex 到<em>分布式</em>锁的演进...",
      "published_at": "2026-07-20T10:00:00Z",
      "read_time": 8,
      "tags": [{"name": "Go", "slug": "go"}]
    }
  ],
  "pagination": {"page": 1, "page_size": 20, "total": 3}
}
```

**说明**：

- MySQL LIKE 匹配 title + content_markdown
- 高亮用 `<em>` 标签包裹匹配片段（前端用 CSS 控制 `<em>` 样式，如背景色或加粗）
- summary 截取匹配位置前后文（约 120 字）

**页面消费**：搜索结果页

### 6. `GET /api/search/popular`（新增）

**响应**：

```json
{
  "data": ["分布式锁", "React 19", "K8s Operator"]
}
```

**说明**：暂无搜索日志表，先返回最近文章的标签名近似（取前 8 个标签）。未来加搜索日志后切换。

**页面消费**：搜索页"热门搜索"侧边栏

### 7. `GET /api/tags`（新增）

**响应**：

```json
{
  "data": [
    {"name": "Go", "slug": "go", "count": 8, "size": "lg"},
    {"name": "前端", "slug": "frontend", "count": 5, "size": "md"},
    {"name": "K8s", "slug": "k8s", "count": 2, "size": "xs"}
  ]
}
```

**说明**：

- `count: number` — 该标签下已发布文章数
- `size: string` — 字号分级（`xs` / `sm` / `md` / `lg` / `xl`），后端按 count 分位数计算（如 0-2=xs, 3-5=sm, 6-10=md, 11-20=lg, 20+=xl）

**页面消费**：首页侧边栏标签云、标签云页

### 8. `GET /api/tags/:slug`（新增）

**响应**：

```json
{
  "name": "Go",
  "slug": "go",
  "count": 8,
  "description": "Go 语言相关文章"
}
```

**页面消费**：标签详情页头部

### 9. `GET /api/tags/:slug/posts`（新增）

**查询参数**：`page`、`page_size`

**响应**：同 `GET /api/posts` 结构（轻量 DTO + tags + read_time）

**页面消费**：标签详情页文章列表

### 10. `GET /api/links`（新增）

**响应**：

```json
{
  "data": [
    {"name": "好友博客", "url": "https://example.com", "description": "一位朋友的技术博客"}
  ]
}
```

**页面消费**：首页侧边栏友链区

### 11. `GET /api/site/about`（新增）

**响应**：

```json
{
  "author": {
    "name": "losita",
    "role": "后端工程师",
    "avatar": "/uploads/avatar.jpg",
    "social": {"github": "https://github.com/losita", "twitter": "", "email": "hi@lexisflow.dev"},
    "bio": ["第一段简介...", "第二段简介..."]
  },
  "sections": [
    {"title": "技能栈", "text": "..."},
    {"title": "联系方式", "text": "..."}
  ]
}
```

**页面消费**：关于页

### 12. `GET /api/media/:id`（新增，无鉴权）

**响应**：文件二进制流，`Content-Type` 按 mime_type，`Cache-Control: public, max-age=31536000`（媒体文件 immutable，filename 用 UUID）

**说明**：公开访问媒体文件，文章内嵌图片用此 URL。

**页面消费**：文章详情页内嵌图片、关于页头像、媒体库预览

### 13. `GET /api/admin/stats/overview`（新增，需 JWT）

**响应**：

```json
{
  "total_posts": 24,
  "published_posts": 18,
  "draft_posts": 6,
  "this_month_new": 3,
  "trends": {
    "total": {"direction": "up", "percent": 12},
    "published": {"direction": "up", "percent": 8},
    "draft": {"direction": "flat", "percent": 0},
    "this_month": {"direction": "up", "percent": 12}
  }
}
```

**说明**：trends 各项对比上月，`direction = "up" | "down" | "flat"`，percent 为整数（保留正负号），flat 时 percent=0。上月数据为 0 时 direction="up" 且 percent=100（避免除零）。

**页面消费**：后台仪表盘统计卡片

### 14. `GET /api/admin/posts`（现有，扩展参数 + 轻量 DTO + tags）

**查询参数**（扩展）：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | 1 | |
| `page_size` | int | 20 | |
| `status` | string | `all` | `all` / `published` / `draft`（现有） |
| `q` | string | 无 | 搜索标题或摘要（新增） |
| `tag` | string | 无 | 按 tag slug 筛选（新增） |

**响应**（轻量 DTO，不含 content_markdown/content_html）：

```json
{
  "data": [
    {
      "id": 1,
      "title": "用 Go 实现一个分布式锁",
      "slug": "implementing-distributed-lock-in-go",
      "status": "published",
      "summary": "...",
      "updated_at": "2026-07-20T14:32:00Z",
      "published_at": "2026-07-20T10:00:00Z",
      "read_time": 8,
      "tags": [{"name": "Go", "slug": "go"}]
    }
  ],
  "pagination": {"page": 1, "page_size": 20, "total": 24}
}
```

**说明**：管理列表默认按 updated_at 倒序（与现有行为一致）。仪表盘"最近文章"复用此接口，取 `page_size=5`。

**页面消费**：后台文章管理列表、后台仪表盘"最近文章"

### 15. `GET /api/admin/posts/:id`（现有，扩展 tags，保留全字段）

**响应**：在现有全字段基础上增加 `tags` 字段。编辑器回填需要 `content_markdown`，故此接口保留全字段（不走轻量 DTO）。

```json
{
  "id": 1,
  "title": "...",
  "slug": "...",
  "summary": "...",
  "content_markdown": "# ...",
  "content_html": "<h1>...</h1>",
  "status": "draft",
  "published_at": null,
  "created_at": "2026-07-20T09:00:00Z",
  "updated_at": "2026-07-20T14:32:00Z",
  "read_time": 8,
  "toc": [...],
  "tags": [{"name": "Go", "slug": "go"}]
}
```

**页面消费**：后台编辑器回填

### 16. `POST /api/admin/posts` 与 `PUT /api/admin/posts/:id`（现有，扩展 tags）

**请求体扩展**：

```json
{
  "title": "...",
  "slug": "...",
  "content_markdown": "...",
  "summary": "...",
  "status": "draft",
  "tags": ["Go", "分布式"]
}
```

**说明**：`tags` 为标签名称数组（字符串数组，不是对象数组）。后端处理：

- 名称不存在则创建新 tag（slug 由名称生成，中文用拼音或 hash，英文转 lowercase-hyphenated）
- 已存在则关联
- 更新时移除不再出现的关联，保留交集
- 不再关联的 tag 若已无任何文章引用，保留 tag 记录（不删除，避免 slug 失效导致旧链接 404）
- 创建/更新时同步计算 read_time 与 toc 并存库

**响应**：返回完整文章（含 tags 字段）

### 17. `GET /api/admin/tags`（新增，需 JWT）

**响应**：

```json
{
  "data": [{"name": "Go", "slug": "go"}, {"name": "前端", "slug": "frontend"}]
}
```

**说明**：编辑器标签输入自动补全用，返回所有标签（不分页，量级小）。响应不带 count/size（管理端不需要）。

**页面消费**：后台编辑器标签输入框

### 18. `GET /api/admin/media`（新增，需 JWT）

**查询参数**：

| 参数 | 类型 | 默认 | 说明 |
|------|------|------|------|
| `page` | int | 1 | |
| `page_size` | int | 20 | |
| `q` | string | 无 | 搜索 original_name |
| `type` | string | `all` | `all` / `image`（按 mime_type 前缀筛选） |
| `sort` | string | `latest` | `latest`（按 uploaded_at 倒序）/ `name`（按 original_name 升序）/ `size`（按 size 倒序） |

**响应**：

```json
{
  "data": [
    {
      "id": 1,
      "filename": "abc123.jpg",
      "original_name": "go-distributed.jpg",
      "url": "/api/media/1",
      "mime_type": "image/jpeg",
      "size": 1258291,
      "width": 1200,
      "height": 630,
      "uploaded_at": "2026-07-20T10:00:00Z"
    }
  ],
  "pagination": {"page": 1, "page_size": 20, "total": 42}
}
```

**页面消费**：后台媒体库

### 19. `POST /api/admin/media`（新增，需 JWT）

**请求**：`multipart/form-data`，字段 `file`（文件）

**响应**（201）：

```json
{
  "id": 10,
  "filename": "uuid-xxx.jpg",
  "original_name": "my-image.jpg",
  "url": "/api/media/10",
  "mime_type": "image/jpeg",
  "size": 1258291,
  "width": 1200,
  "height": 630,
  "uploaded_at": "2026-07-26T12:00:00Z"
}
```

**说明**：

- 文件存储到本地 `backend/uploads/`（路径可配置）
- filename 用 UUID + 原扩展名避免冲突
- 图片类型（mime_type 以 `image/` 开头）解析宽高
- 限制单文件 ≤ 10MB，超出返回 413 + `FILE_TOO_LARGE`
- 允许的 mime_type 白名单：`image/jpeg`、`image/png`、`image/gif`、`image/webp`、`image/svg+xml`

### 20. `DELETE /api/admin/media/:id`（新增，需 JWT）

**响应**：204 No Content

**说明**：删除数据库记录 + 本地文件。文件不存在时只删库记录（不报错）。

## 跨页面公共组件字段需求

| 组件 | 复用页面 | 必需字段 |
|------|---------|---------|
| `PostCard` | 首页/归档/标签详情/搜索/404 热门 | `title, slug, summary, published_at, read_time, tags` |
| `TagPill` | 多处 | `name, slug` |
| `Pagination` | 列表页 | `page, page_size, total` |
| `AuthorCard` | 文章详情/关于页 | `name, role, avatar, bio, social{github,twitter,email}` |
| `TocNav` | 文章详情 | `items: {id, text, level}[]` |
| `MediaCard` | 媒体库 | `id, url, original_name, size, mime_type, width, height, uploaded_at` |
| `SiteHeader` | 公开页全局 | 站点名+导航（前端硬编码，无后端字段） |
| `AdminSidebar` | 后台全局 | 用户名+退出链接（前端硬编码） |

## 关键决策（待 owner 确认）

> 以下决策由浮浮酱基于工程判断拍板，owner 未明确确认过。按 AGENTS.md 规则在任务结束时主动摆给 owner 过目。

### C1. 搜索实现：MySQL LIKE（浮浮酱推荐）
- 用 `LIKE %q%` 匹配 title + content_markdown
- 不引入 Elasticsearch/Meilisearch（YAGNI，文章量级 < 1000）
- 高亮由后端在 summary 中插入 `<em>` 标签
- 影响面：搜索性能在万级文章以下可接受；未来量大可平滑迁移到全文索引或搜索引擎

### C2. 阅读时间：字数估算（浮浮酱推荐）
- 中文按字符数 / 300，英文按单词数 / 200，取整（最小 1）
- 在文章创建/更新时计算并存储到 `posts.read_time`
- 影响面：posts 表新增 INT 字段

### C3. TOC 提取：服务端生成（浮浮酱推荐）
- 创建/更新文章时从 markdown 解析 H1-H3，生成 toc JSON 存入 `posts.toc`
- 避免每次查询解析
- 影响面：posts 表新增 TEXT 字段

### C4. 媒体存储：本地磁盘（浮浮酱推荐）
- 存到 `backend/uploads/`，通过 `/api/media/:id` 公开访问
- 不引入 S3/OSS（YAGNI，单机部署）
- 文件名用 UUID 避免冲突
- 影响面：备份需包含 uploads 目录；前端通过 `/api/media/:id` 引用图片，不直接走 CDN

### C5. 标签管理：编辑器内联（浮浮酱推荐）
- 不做独立标签管理后台页面
- 标签在文章编辑器内通过 tag-input 创建/关联
- `GET /api/admin/tags` 仅用于自动补全
- 标签 description 字段暂不做编辑入口（YAGNI），通过 SQL 维护

### C6. 登录字段：username 保留（浮浮酱推荐）
- login.html 原型用 email/password，但 `blog-core-backend` 已定 username
- 决策：保留 username，前端登录页 label 改为"用户名"
- 理由：单管理员场景，username 更通用；email 需邮件服务验证，YAGNI

### C7. 热门文章：按最新发布近似（浮浮酱推荐）
- 暂无阅读量统计
- `GET /api/posts?sort=popular` 暂返回最近发布的文章（与 sort=recent 相同结果）
- 未来加阅读量后切换排序逻辑

### C8. 关于页内容：site_info 单行表（浮浮酱推荐）
- 用单行表存博主信息 + 关于页段落
- 不做 CMS 多页面（YAGNI）
- 内容通过迁移文件初始化（INSERT 单行）

### C9. 友链排序：sort_order 字段（浮浮酱推荐）
- 友链按 sort_order 升序，同序按 created_at
- 暂不做友链管理后台（YAGNI），通过迁移/SQL 维护

### C10. 仪表盘"最近文章"：复用 admin/posts（浮浮酱推荐）
- 不为 dashboard 单独造接口
- `GET /api/admin/posts?page=1&page_size=5`，前端按 updated_at 倒序取前 5（管理列表默认排序）
- 影响面：无新增接口

### C11. 标签 slug 生成规则（浮浮酱推荐）
- 英文标签：转 lowercase，空格转 `-`，如 `Distributed Systems` → `distributed-systems`
- 中文标签：用拼音首字母 + 短 hash，如 `分布式` → `fen-bu-shi-a1b2`（避免纯拼音太长）
- 冲突时追加 `-2`、`-3`
- 影响面：标签创建逻辑；前端不感知，只传 name 数组

### C12. 列表轻量 DTO（浮浮酱推荐）
- 公开列表 `GET /api/posts` 与管理列表 `GET /api/admin/posts` 不返回 `content_markdown` / `content_html`
- 详情接口仍返回全字段
- 影响面：BREAKING 改动（现有列表接口返回全字段）；但现有前端未实现，无实际影响

### C13. singleflight 防缓存击穿（owner 已确认）
- 所有缓存查询的 DB 回源用 `golang.org/x/sync/singleflight` 合并
- 同一 key 并发回源只查一次 DB
- 封装为通用 `cacheLoader.GetOrLoad` helper，各 service 复用
- 影响面：新增 `golang.org/x/sync` 依赖；service 层 GetXxx 方法内部包裹；新增 `service/cache_loader.go`

### C14. TTL 策略：长 TTL 仅作兜底（owner 已确认）
- **TTL 仅作兜底，不是主要失效手段**：平时文章更新由 GORM 钩子立即删缓存，TTL 用不到
- **TTL 触发场景**：长期不更新文章时 TTL 自动清理；钩子 Del 失败或数据漂移时 TTL 兜底
- 兜底 TTL：所有缓存 key 统一 7 天，防止内存无限增长
- 不为不同数据类型设不同 TTL（KISS），统一 7 天
- 影响面：`config.cache.ttl` 默认值 `168h`（7d）；失效主策略在 GORM 钩子实现

### C15. 失效方式：删缓存而非更新缓存（浮浮酱推荐，owner 默认认可）
- 写动作触发 Del，下次读时重建
- 不用 write-through（更新缓存），原因：
  1. 简单可靠，避免写放大
  2. singleflight 兜底后，删缓存的代价（首次读重建）被大幅降低
  3. 更新缓存需序列化完整 DTO，写放大严重
  4. 删缓存对一致性要求低（即使 Del 失败，TTL 兜底）
- 影响面：所有失效逻辑统一用 Del / DeleteByPattern

### C16. 通配删除：SCAN + DEL（浮浮酱推荐）
- `tags:slug:{slug}:posts:*`、`post:slug:*:related:*` 等模式匹配用 SCAN 迭代 + DEL
- 不用 KEYS（阻塞 Redis）
- 封装为 `Cache.DeleteByPattern(ctx, pattern)` 方法
- 影响面：Cache 接口新增方法；Redis 实现用 SCAN

### C17. 缓存失效：GORM 钩子自动触发，service 层零侵入（owner 已确认）
- **方案**：在 `model.Post` / `Tag` / `PostTag` / `SiteInfo` / `Link` 上注册 `AfterCreate` / `AfterUpdate` / `AfterDelete` 钩子，DB 变更后异步触发缓存失效
- **为什么不用 service 层手动 Del**：
  1. 业务代码与缓存解耦：service 层只关心业务逻辑，不感知缓存存在
  2. 避免遗漏：新增写操作时无需记得补 Del 调用，钩子自动覆盖
  3. 维护成本低：失效逻辑集中在 `model/hooks.go` 与 `service/cache.go` 的 adapter，单一事实源
- **为什么用粗粒度全删而非精细化失效**：
  1. 精细化需在 service 层记录 old/new 值，违反解耦目标
  2. 博客数据量小，全删成本可接受
  3. singleflight 兜底后，全删导致的首次读重建代价被合并回源吸收
- **为什么异步触发**：避免阻塞 DB 事务，缓存失效失败不影响业务写成功
- **实现**：
  - `model/hooks.go` 定义 `CacheInvalidator` 接口与全局注入方法 `SetCacheInvalidator`
  - `service/cache.go` 的 `cacheInvalidatorAdapter` 实现该接口
  - `app.go` 装配阶段 `fx.Invoke` 调用 `model.SetCacheInvalidator(service.NewCacheInvalidator(cache))`
- 影响面：新增 `model/hooks.go`；`service/cache.go` 新增 adapter；`app.go` 新增 Invoke；service 层移除所有显式 Del 调用

## ADDED Requirements

### Requirement: 标签体系
系统 SHALL 提供标签 CRUD 与公开查询能力，文章 SHALL 能关联多个标签。

#### Scenario: 创建文章时附带新标签
- **WHEN** 管理员 POST `/api/admin/posts`，body 含 `tags: ["Go", "新标签"]`
- **THEN** 系统对已存在的 "Go" 直接关联，对 "新标签" 创建 tag 记录（slug 自动生成）后关联
- **AND** 返回 201 + 文章含 tags 字段

#### Scenario: 更新文章标签
- **WHEN** 管理员 PUT `/api/admin/posts/:id`，tags 变更
- **THEN** 系统同步 post_tags 关联（增删），保留交集
- **AND** 不再关联的 tag 若已无任何文章引用，保留 tag 记录（不删除）

#### Scenario: 标签云
- **WHEN** 任意用户 GET `/api/tags`
- **THEN** 返回所有有已发布文章的标签，含 count 与 size 分级

#### Scenario: 标签下文章列表
- **WHEN** 任意用户 GET `/api/tags/:slug/posts`
- **THEN** 返回该标签下所有已发布文章（分页），按 published_at 倒序

### Requirement: 归档接口
系统 SHALL 提供按年份分组的归档接口。

#### Scenario: 获取归档
- **WHEN** 任意用户 GET `/api/archive`
- **THEN** 返回按年份分组的精简文章列表，年份倒序，组内按发布时间倒序

### Requirement: 搜索接口
系统 SHALL 提供关键字搜索接口，支持高亮。

#### Scenario: 搜索文章
- **WHEN** 任意用户 GET `/api/search?q=分布式`
- **THEN** 返回 title 或 content_markdown 匹配的文章，summary 中匹配片段用 `<em>` 包裹
- **AND** 响应含分页

#### Scenario: 空关键字
- **WHEN** q 为空字符串
- **THEN** 返回 400 + `INVALID_REQUEST`

### Requirement: 媒体库
系统 SHALL 提供媒体文件上传、列表、删除与公开访问能力。

#### Scenario: 上传图片
- **WHEN** 管理员 POST `/api/admin/media`，multipart 含 image/jpeg 文件
- **THEN** 系统保存文件到 uploads/，解析宽高，写入 media 表
- **AND** 返回 201 + 媒体元数据

#### Scenario: 上传超大文件
- **WHEN** 文件大小 > 10MB
- **THEN** 返回 413 + `FILE_TOO_LARGE`

#### Scenario: 上传非法文件类型
- **WHEN** mime_type 不在白名单
- **THEN** 返回 400 + `INVALID_FILE_TYPE`

#### Scenario: 删除媒体
- **WHEN** 管理员 DELETE `/api/admin/media/:id`
- **THEN** 删除数据库记录与本地文件，返回 204

#### Scenario: 公开访问媒体
- **WHEN** 任意用户 GET `/api/media/:id`
- **THEN** 返回文件二进制流，Content-Type 按 mime_type

### Requirement: 关于页内容
系统 SHALL 提供关于页的博主信息与内容段落。

#### Scenario: 获取关于页
- **WHEN** 任意用户 GET `/api/site/about`
- **THEN** 返回 author 信息（含社交链接、多段 bio）与 sections 数组

### Requirement: 友链
系统 SHALL 提供友链列表接口。

#### Scenario: 获取友链
- **WHEN** 任意用户 GET `/api/links`
- **THEN** 返回所有友链，按 sort_order 升序

### Requirement: 仪表盘统计
系统 SHALL 提供后台仪表盘聚合统计接口。

#### Scenario: 获取统计
- **WHEN** 管理员 GET `/api/admin/stats/overview`
- **THEN** 返回 total_posts、published_posts、draft_posts、this_month_new 与各趋势百分比

### Requirement: 相关文章
系统 SHALL 提供按标签关联的相关文章推荐。

#### Scenario: 获取相关文章
- **WHEN** 任意用户 GET `/api/posts/:slug/related`
- **THEN** 返回与该文章共享标签最多的 N 篇其他已发布文章（排除自身）
- **AND** 无标签时返回最近发布的 N 篇

### Requirement: 文章详情增强字段
系统 SHALL 在文章详情响应中提供 TOC、read_time、author 字段。

#### Scenario: TOC 生成
- **WHEN** 管理员创建/更新文章
- **THEN** 系统从 markdown 提取 H1-H3 生成 toc，存入 posts.toc 字段
- **AND** GET `/api/posts/:slug` 响应含 toc 数组

#### Scenario: read_time 计算
- **WHEN** 管理员创建/更新文章
- **THEN** 系统按字数估算阅读时间（分钟），存入 posts.read_time
- **AND** GET `/api/posts/:slug` 响应含 read_time

#### Scenario: author 注入
- **WHEN** 任意用户 GET `/api/posts/:slug`
- **THEN** 响应 author 字段从 site_info 表读取

## MODIFIED Requirements

### Requirement: 文章列表（公开）
扩展 `GET /api/posts`：

- 查询参数增加 `sort`（`recent` 默认 / `popular`）、`tag`（按 tag slug 筛选）
- 响应改为轻量 DTO（去掉 content_markdown/content_html）
- 响应每篇文章增加 `tags: Tag[]`、`read_time: number` 字段

### Requirement: 文章详情（公开）
扩展 `GET /api/posts/:slug` 响应：增加 `toc: TocItem[]`、`read_time: number`、`author: Author`、`tags: Tag[]` 字段。

### Requirement: 文章列表（管理）
扩展 `GET /api/admin/posts`：

- 查询参数增加 `q`（搜索标题/摘要）、`tag`（按 tag slug 筛选）
- 响应改为轻量 DTO（去掉 content_markdown/content_html）
- 响应每篇增加 `tags: Tag[]`、`read_time: number`

### Requirement: 文章详情（管理）
扩展 `GET /api/admin/posts/:id` 响应：增加 `tags: Tag[]`、`read_time: number`、`toc: TocItem[]`（保留全字段，编辑器回填需要 content_markdown）。

### Requirement: 文章创建/更新
扩展 `POST/PUT /api/admin/posts` 请求体：支持 `tags: string[]`（标签名称数组）。创建/更新时同步计算 read_time 与 toc。

## REMOVED Requirements
无（本 spec 仅扩展，不移除任何现有能力）。
