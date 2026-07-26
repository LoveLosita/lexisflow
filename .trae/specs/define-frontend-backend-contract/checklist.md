# Checklist

> change-id: `define-frontend-backend-contract`
> 验收检查清单，每完成一项打勾。所有项必须通过才算阶段完成。

## 数据模型与迁移（后端）

- [ ] `tags` 表结构与 spec 一致（含 slug 唯一索引、description 可空）
- [ ] `post_tags` 关联表主键（post_id, tag_id）与索引（tag_id, post_id）正确，外键 ON DELETE CASCADE
- [ ] `media` 表字段完整（含 width/height 可空、url、uploaded_at 索引）
- [ ] `links` 表含 sort_order 与索引
- [ ] `site_info` 单行表结构正确（id 固定=1，author_bio/about_sections 为 TEXT 存 JSON）
- [ ] `posts` 表扩展 `read_time`（INT NOT NULL DEFAULT 0）、`toc`（TEXT NULL）字段
- [ ] up/down 迁移成对，可干净执行（`make migrate-up` + `make migrate-down` 三次回滚干净）
- [ ] `site_info` 初始化数据已 INSERT（单行，含博主信息占位）

## Repository 层（后端）

- [ ] `TagRepository` 含 Create/GetBySlug/ListAll/ListWithCount/SyncPostTags/ListByPostID/CountPostsByTag
- [ ] `TagRepository.SyncPostTags` 正确保留交集，无引用 tag 保留记录
- [ ] `MediaRepository` 含 Create/GetByID/List（支持 q/type/sort/分页）/Delete
- [ ] `LinkRepository` 含 ListAll（按 sort_order 升序）
- [ ] `SiteInfoRepository` 含 GetSingleton/Update

## Service 层（后端）

- [ ] `TagService` 标签云含 count 与 size 分级（xs/sm/md/lg/xl 按 count 分位数）
- [ ] `TagService` SyncPostTags 正确同步关联，无引用的 tag 保留记录
- [ ] `TagService` slug 生成规则正确（英文 lowercase-hyphenated，中文拼音首字母+短 hash，冲突追加 -2/-3）
- [ ] `PostService` Create/Update 计算 read_time（中文 /300，英文 /200，最小 1）
- [ ] `PostService` Create/Update 生成 toc（H1-H3，含 id/text/level）
- [ ] `PostService` GetPublishedBySlug 注入 author（来自 site_info）与 tags
- [ ] `PostService` ListPublished 改为轻量 DTO（不含 content_markdown/content_html），响应含 tags 与 read_time
- [ ] `PostService` ListPublished 支持 sort（recent/popular）与 tag 参数
- [ ] `PostService` ListAll 改为轻量 DTO，支持 q 与 tag 参数
- [ ] `PostService` Archive 按年份倒序，组内按 published_at 倒序
- [ ] `PostService` Related 按共享标签排序，无标签回退最近发布，排除自身
- [ ] `SearchService` LIKE 匹配 title + content_markdown
- [ ] `SearchService` 高亮用 `<em>` 包裹，summary 截取匹配位置前后文约 120 字
- [ ] `SearchService` q 为空返回 400 + INVALID_REQUEST
- [ ] `MediaService` Upload 保存文件 + 解析宽高 + 限制 10MB + mime 白名单
- [ ] `MediaService` Delete 删库 + 删文件（文件不存在时只删库）
- [ ] `MediaService` GetByID 返回正确 Content-Type + Cache-Control immutable
- [ ] `StatsService` Overview 含 total/published/draft/this_month_new + 趋势（up/down/flat）
- [ ] `StatsService` 上月为 0 时 percent=100（避免除零）
- [ ] `SiteInfoService` GetAbout 返回 author（含 bio 数组）+ sections 数组
- [ ] `LinkService` ListLinks 按 sort_order 升序

## HTTP 层（后端）

- [ ] 公开新路由注册：`/api/archive`、`/api/search`、`/api/search/popular`
- [ ] 公开新路由注册：`/api/tags`、`/api/tags/:slug`、`/api/tags/:slug/posts`
- [ ] 公开新路由注册：`/api/links`、`/api/site/about`、`/api/media/:id`
- [ ] 公开新路由注册：`/api/posts/:slug/related`（不与 `/api/posts/:slug` wildcard 冲突）
- [ ] 管理新路由注册并应用 RequireAuth：`/api/admin/stats/overview`、`/api/admin/media`（GET/POST/DELETE）、`/api/admin/tags`
- [ ] `PostController` 公开列表响应为轻量 DTO（无 content_markdown/content_html）+ tags + read_time
- [ ] `PostController` 公开列表支持 sort/tag 查询参数
- [ ] `PostController` 公开详情响应含 toc + read_time + author + tags
- [ ] `PostController` 管理列表支持 q/tag 参数，响应为轻量 DTO + tags
- [ ] `PostController` 管理详情响应含 tags（保留全字段）
- [ ] `PostController` 创建/更新支持 tags 字段（请求体 Tags []string）
- [ ] `MediaController` 上传接受 multipart/form-data，限制 10MB
- [ ] `MediaController` 公开访问返回正确 Content-Type + Cache-Control
- [ ] 错误响应统一格式 `{"error":{"code","message"}}`
- [ ] 新增错误码：`FILE_TOO_LARGE`（413）、`INVALID_FILE_TYPE`（400）

## 缓存层（后端）

- [ ] `service/cache_loader.go` 实现 `cacheLoader.GetOrLoad`（cache-aside + singleflight 合并回源）
- [ ] 单元测试验证 singleflight 合并：并发 N goroutine 同一 key 只回源一次 DB
- [ ] Cache 接口新增 `DeleteByPattern(ctx, pattern)`，Redis 实现用 SCAN + DEL（不用 KEYS）
- [ ] 单元测试验证 `DeleteByPattern` 通配删除正确
- [ ] key 前缀统一为 `lexisflow:`（部署时清理旧 key）
- [ ] `config.cache.ttl` 默认值 `168h`（7 天，仅作兜底，主策略是钩子自动失效）
- [ ] 文章详情缓存 value 为完整响应 DTO（含 toc/read_time/author/tags），不是 model.Post
- [ ] `PostService` GetPublishedBySlug 走 cacheLoader
- [ ] `PostService` Archive 走 cacheLoader
- [ ] `PostService` Related 走 cacheLoader（limit 拼入 key）
- [ ] `TagService` ListCloud 走 cacheLoader
- [ ] `TagService` GetBySlug 走 cacheLoader
- [ ] `TagService` ListPostsByTagSlug 走 cacheLoader（分页参数拼入 key）
- [ ] `SiteInfoService` GetAbout 走 cacheLoader
- [ ] `LinkService` ListLinks 走 cacheLoader
- [ ] SearchService PopularTerms 走 cacheLoader
- [ ] **GORM 钩子自动失效（主策略）**：
  - [ ] `model/hooks.go` 定义 `CacheInvalidator` 接口与 `SetCacheInvalidator` 全局注入方法
  - [ ] `Post` / `Tag` / `PostTag` / `SiteInfo` / `Link` 注册 `AfterCreate` / `AfterUpdate` / `AfterDelete` 钩子，异步触发对应失效方法
  - [ ] `service/cache.go` 的 `cacheInvalidatorAdapter` 实现 `model.CacheInvalidator` 接口
  - [ ] `app.go` 装配阶段 `fx.Invoke` 调用 `model.SetCacheInvalidator(service.NewCacheInvalidator(cache))`
  - [ ] service 层（PostService/TagService/SiteInfoService 等）移除所有显式 Del 调用，缓存失效由钩子自动完成
- [ ] **失效范围（粗粒度全删，按表触发）**：
  - [ ] `Post` After* 触发：`DeleteByPattern(post:slug:*)` + `Del(archive)` + `DeleteByPattern(tags:slug:*)` + `Del(tags:cloud)` + `Del(search:popular)`
  - [ ] `Tag`/`PostTag` After* 触发：`Del(tags:cloud)` + `DeleteByPattern(tags:slug:*)` + `DeleteByPattern(post:slug:*:related:*)` + `Del(search:popular)`
  - [ ] `SiteInfo` AfterUpdate 触发：`Del(site:about)` + `DeleteByPattern(post:slug:*)`（author 注入）
  - [ ] `Link` After* 触发：`Del(links)`
- [ ] 降级：Redis 故障时 `Cache.Get` 返回非 nil 错误 → 降级查 DB，业务不中断
- [ ] 降级：`Cache.Set`/`Cache.Del` 失败 → 静默忽略，不影响响应（TTL 兜底）
- [ ] 降级：Redis 故障时 singleflight 仍生效，防止 DB 被打爆

## 装配（后端）

- [ ] `app.go` 注册所有新构造函数到 fx
- [ ] fx 依赖图完整，无 missing dependency
- [ ] 媒体存储路径可配置（默认 `backend/uploads/`）
- [ ] `RouteDeps` 扩展新 controller 字段
- [ ] 应用启动监听端口与 config 一致（统一 8080 或 8081，修复配置不一致）
- [ ] 停止时优雅关闭

## 测试（后端）

- [ ] service 层单元测试覆盖率 ≥ 70%
- [ ] `tag_service` 覆盖云/详情/SyncPostTags 交集保留/slug 生成
- [ ] `search_service` 覆盖高亮生成、空 q 校验、summary 截取
- [ ] `stats_service` 覆盖趋势计算（up/down/flat、上月为 0）
- [ ] `media_service` 覆盖上传/删除/超大文件/非法 mime
- [ ] `post_service` 覆盖 archive/related/read_time/toc/轻量 DTO
- [ ] 集成测试用 testcontainers，`//go:build integration` 隔离
- [ ] `tag_repo` 集成测试覆盖 CRUD + 关联 + count + SyncPostTags
- [ ] `media_repo` 集成测试覆盖 CRUD + 排序 + 筛选
- [ ] `go test ./...` 默认不跑集成测试，全绿
- [ ] `go test -tags=integration ./...` 在有 Docker 环境下全绿

## 契约对齐（前端 13 页面字段满足）

- [ ] 首页：`GET /api/posts`（含 sort/tag）+ `GET /api/tags` + `GET /api/links` 字段满足
- [ ] 文章详情：`GET /api/posts/:slug` + `GET /api/posts/:slug/related` 字段满足
- [ ] 归档：`GET /api/archive` 字段满足（含 year/post_count/posts）
- [ ] 标签云：`GET /api/tags` 字段满足（含 count/size）
- [ ] 标签详情：`GET /api/tags/:slug` + `GET /api/tags/:slug/posts` 字段满足
- [ ] 搜索：`GET /api/search` + `GET /api/search/popular` 字段满足（含 `<em>` 高亮）
- [ ] 关于：`GET /api/site/about` 字段满足（含 author.bio 数组、sections 数组）
- [ ] 404：`GET /api/posts?sort=popular&limit=5` 字段满足
- [ ] 登录：`POST /api/auth/login` 字段满足（username + password，返回 token + expires_at）
- [ ] 仪表盘：`GET /api/admin/stats/overview` + `GET /api/admin/posts?page_size=5` 字段满足
- [ ] 文章管理：`GET /api/admin/posts`（含 q/tag/status）字段满足
- [ ] 编辑器：`GET /api/admin/posts/:id` + `GET /api/admin/tags` + POST/PUT 字段满足（含 tags 数组）
- [ ] 媒体库：`GET/POST/DELETE /api/admin/media` 字段满足

## 前端实现（粗粒度验收）

- [ ] 前端工程骨架就绪（路由、API client、JWT 拦截器、全局样式、公共组件）
- [ ] 13 个页面还原原型图（视觉一致性）
- [ ] 响应式适配（sm/md/lg/xl 断点）
- [ ] 暗色模式切换正常（CSS 变量层切换，无 FOUC）
- [ ] 后台 CRUD 联调通过（文章/媒体）
- [ ] 前后端联调，所有页面真实数据正常显示

## 文档与规范

- [ ] `implementation-notes/2026-07-26.md` 追加 C1-C12 决策
- [ ] grep 检查全仓库无 Trae 字样（排除 .trae/）
- [ ] AGENTS.md 已遵守（commit 中文 + 类型标签、决策日志格式）
- [ ] commit message 指向 `implementation-notes/2026-07-26.md`（`See: implementation-notes/2026-07-26.md`）
