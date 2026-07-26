# Tasks

> change-id: `define-frontend-backend-contract`
> 实现顺序：后端按「数据模型 → Repository → Service → Controller → 装配 → 测试」推进；前端可与后端并行开工，前端任务在阶段 7。
> 前后端可并行：前端基于本 spec 的 API 契约开发，后端实现期间前端用 mock 数据。

## 阶段 1：数据模型与迁移（后端）

- [x] Task 1: 新增 tags / post_tags / media / links / site_info 表迁移 + posts 表扩展
  - [ ] SubTask 1.1: 创建 `000002_tags.up.sql` / `down.sql`（tags + post_tags，含索引与外键）
  - [ ] SubTask 1.2: 创建 `000003_media_links_siteinfo.up.sql` / `down.sql`（media + links + site_info）
  - [ ] SubTask 1.3: 创建 `000004_posts_enhance.up.sql` / `down.sql`（posts 增加 read_time INT、toc TEXT）
  - [ ] SubTask 1.4: site_info 初始化数据（INSERT 单行，含博主信息占位）
  - [ ] 验证：`make migrate-up` 成功，`make migrate-down` 干净回滚（按逆序回滚 004→003→002）

## 阶段 2：模型与 Repository（后端）

- [x] Task 2: 定义新 GORM 模型
  - [ ] SubTask 2.1: `model/tag.go`（Tag 实体）、`model/post_tag.go`（PostTag 关联）
  - [ ] SubTask 2.2: `model/media.go`、`model/link.go`、`model/site_info.go`
  - [ ] SubTask 2.3: `model/post.go` 增加 ReadTime、Toc 字段（GORM tag + JSON tag）
  - [ ] 验证：`go vet ./...` 通过
- [x] Task 3: 实现新 Repository
  - [ ] SubTask 3.1: `tag_repo.go`（Create、GetBySlug、ListAll、ListWithCount、SyncPostTags、ListByPostID、CountPostsByTag）
  - [ ] SubTask 3.2: `media_repo.go`（Create、GetByID、List（支持 q/type/sort/分页）、Delete）
  - [ ] SubTask 3.3: `link_repo.go`（ListAll，按 sort_order 升序）
  - [ ] SubTask 3.4: `site_info_repo.go`（GetSingleton、Update）
  - [ ] 验证：`go build ./...` 通过

## 阶段 3：Service 层（后端，可并行）

> Task 9b（缓存层基础设施）应最先完成，Task 4-9 的缓存逻辑依赖 cacheLoader。

- [x] Task 4: 实现 TagService
  - [ ] SubTask 4.1: 标签云 ListCloud（含 count 与 size 分级，xs/sm/md/lg/xl 按 count 分位数）— 走缓存
  - [ ] SubTask 4.2: 标签详情 GetBySlug、标签下文章列表 ListPostsByTagSlug — 走缓存（分页参数拼入 key）
  - [ ] SubTask 4.3: SyncPostTags（创建/更新文章时同步关联，保留交集，无引用 tag 保留记录）— 缓存失效由 GORM 钩子自动触发（PostTag After* → InvalidateOnTagChange），service 层无需手动 Del
  - [ ] SubTask 4.4: 标签 slug 生成（英文 lowercase-hyphenated，中文拼音首字母+短 hash，冲突追加 -2/-3）
  - [ ] 验证：单元测试覆盖（含缓存命中场景）
- [x] Task 5: 扩展 PostService
  - [ ] SubTask 5.1: Create/Update 时计算 read_time（中文 /300，英文 /200，最小 1）、生成 toc（H1-H3）、同步 tags
  - [ ] SubTask 5.2: GetPublishedBySlug 响应注入 author（来自 site_info）与 tags；**缓存改为存完整响应 DTO（含 toc/read_time/author/tags），不是 model.Post**
  - [ ] SubTask 5.3: ListPublished 改为轻量 DTO（不含 content_markdown/content_html），响应含 tags 与 read_time；支持 sort 与 tag 参数
  - [ ] SubTask 5.4: ListAll 改为轻量 DTO，支持 q、tag 参数
  - [ ] SubTask 5.5: Archive（按年份分组，年份倒序，组内 published_at 倒序）— 走缓存
  - [ ] SubTask 5.6: Related（按共享标签排序，无标签回退最近发布，排除自身）— 走缓存
  - [ ] SubTask 5.7: 缓存失效由 GORM 钩子自动触发（Post After* → InvalidateOnPostChange），service 层移除所有显式 Del 调用
  - [ ] 验证：单元测试覆盖（含缓存命中场景）
- [x] Task 6: 实现 SearchService
  - [ ] SubTask 6.1: Search（LIKE 匹配 title + content_markdown + `<em>` 高亮，summary 截取匹配位置前后文约 120 字）
  - [ ] SubTask 6.2: PopularTerms（暂返回最近文章的标签名，前 8 个）
  - [ ] 验证：单元测试覆盖高亮生成与空 q 校验
- [x] Task 7: 实现 MediaService
  - [ ] SubTask 7.1: Upload（保存文件到 uploads/ + UUID 文件名 + 解析图片宽高 + 写库 + 限制 10MB + mime 白名单校验）
  - [ ] SubTask 7.2: List（支持 q/type/sort/分页）
  - [ ] SubTask 7.3: Delete（删库 + 删文件，文件不存在时只删库）
  - [ ] SubTask 7.4: GetByID（公开访问流，按 mime_type 设 Content-Type，Cache-Control immutable）
  - [ ] 验证：单元测试 + 集成测试
- [x] Task 8: 实现 StatsService
  - [x] SubTask 8.1: Overview（总数/已发布/草稿/本月新增 + 对比上月的趋势百分比，上月为 0 时 percent=100）
  - [ ] 验证：单元测试（待 Task 14 补充）
- [x] Task 9: 实现 SiteInfoService 与 LinkService
  - [ ] SubTask 9.1: GetAbout（author + sections，bio 与 sections 从 JSON 反序列化）— 走缓存
  - [ ] SubTask 9.2: ListLinks（按 sort_order 升序）— 走缓存
  - [ ] SubTask 9.3: 缓存失效由 GORM 钩子自动触发（SiteInfo AfterUpdate → InvalidateOnSiteInfoChange；Link After* → InvalidateOnLinkChange），service 层无需手动 Del
  - [ ] 验证：单元测试（含缓存命中场景）

- [x] Task 9b: 实现缓存层基础设施（singleflight + cacheLoader + DeleteByPattern）
  - [ ] SubTask 9b.1: 新增 `golang.org/x/sync` 依赖
  - [ ] SubTask 9b.2: 实现 `service/cache_loader.go`：`cacheLoader` 结构 + `GetOrLoad(ctx, key, ttl, load)` 方法（cache-aside + singleflight.Do 合并回源）
  - [ ] SubTask 9b.3: Cache 接口新增 `DeleteByPattern(ctx, pattern)` 方法，Redis 实现用 SCAN + DEL（避免 KEYS 阻塞）
  - [ ] SubTask 9b.4: key 前缀统一升级为 `lexisflow:`（迁移：部署时 FLUSHDB 清旧 key，博客未上线无数据风险）
  - [ ] SubTask 9b.5: config.cache.ttl 默认值改为 `168h`（7 天，仅作兜底）
  - [ ] 验证：单元测试覆盖 singleflight 合并（并发 N goroutine 只回源一次）、DeleteByPattern 通配删除、降级（Redis 故障仍返回数据）

- [x] Task 9c: 实现 GORM 钩子自动失效缓存（service 层零侵入）
  - [ ] SubTask 9c.1: 新增 `model/hooks.go`：定义 `CacheInvalidator` 接口（InvalidateOnPostChange/TagChange/SiteInfoChange/LinkChange）与 `SetCacheInvalidator` 全局注入方法
  - [ ] SubTask 9c.2: 为 `Post` / `Tag` / `PostTag` / `SiteInfo` / `Link` 注册 `AfterCreate` / `AfterUpdate` / `AfterDelete` 钩子，异步调用对应失效方法（避免阻塞 DB 事务）
  - [ ] SubTask 9c.3: 在 `service/cache.go` 新增 `cacheInvalidatorAdapter` 实现 `model.CacheInvalidator`，按表全删策略（Post → post:slug:* + archive + tags:slug:* + tags:cloud + search:popular 等）
  - [ ] SubTask 9c.4: 在 `app.go` 装配阶段 `fx.Invoke` 调用 `model.SetCacheInvalidator(service.NewCacheInvalidator(cache))`
  - [ ] SubTask 9c.5: 移除 service 层（PostService/TagService/SiteInfoService 等）所有显式 Del 调用，缓存失效完全由钩子自动完成
  - [ ] 验证：`go build ./...` + `go vet ./...` 通过；service 层无残留 `cache.Del` / `cache.DeleteByPattern` 调用（grep 检查）

## 阶段 4：HTTP 层（后端）

- [x] Task 10: 实现新 Controller
  - [x] SubTask 10.1: `tag_controller.go`（公开标签云/详情/标签下文章 + 管理标签列表）
  - [x] SubTask 10.2: `media_controller.go`（公开访问 + 管理列表/上传/删除）
  - [x] SubTask 10.3: `site_controller.go`（关于页 + 友链）
  - [x] SubTask 10.4: `stats_controller.go`（仪表盘统计）
  - [x] SubTask 10.5: `search_controller.go`（搜索 + 热门词）
  - [x] SubTask 10.6: archive/related 并入 `post_controller.go`（新增 handler）
  - [x] 验证：`go build ./...` 通过
- [x] Task 11: 扩展 PostController
  - [x] SubTask 11.1: 公开列表/详情响应新字段（tags/read_time/toc/author）；列表改轻量 DTO
  - [x] SubTask 11.2: 管理列表支持 q/tag 参数；列表改轻量 DTO
  - [x] SubTask 11.3: 创建/更新支持 tags 字段（请求体加 Tags []string）
  - [x] SubTask 11.4: 新增 Related、Archive handler
  - [x] 验证：`go build ./...` 通过
- [x] Task 12: 扩展路由
  - [x] SubTask 12.1: 注册公开新路由（`/api/archive`、`/api/search`、`/api/search/popular`、`/api/tags`、`/api/tags/:slug`、`/api/tags/:slug/posts`、`/api/links`、`/api/site/about`、`/api/media/:id`、`/api/posts/:slug/related`）— 注意避免与 `/api/posts/:slug` wildcard 冲突
  - [x] SubTask 12.2: 注册管理新路由并应用 RequireAuth（`/api/admin/stats/overview`、`/api/admin/media` GET/POST/DELETE、`/api/admin/tags`）
  - [x] 验证：路由表完整，鉴权分组正确，`go build ./...` 通过

## 阶段 5：装配与测试（后端）

- [x] Task 13: app.go 注册新依赖
  - [x] SubTask 13.1: 注册新 repository/service/controller 构造函数到 fx
  - [x] SubTask 13.2: 配置媒体存储路径（默认 `backend/uploads/`，可配置）
  - [x] SubTask 13.3: RouteDeps 扩展新 controller 字段
  - [x] 验证：`go build ./...` 与 `go vet ./...` 通过，fx 依赖图完整
- [x] Task 14: 单元测试
  - [x] SubTask 14.1: `tag_service_test`（云/详情/SyncPostTags 交集保留/slug 生成）
  - [x] SubTask 14.2: `search_service_test`（高亮生成、空 q 校验、summary 截取）
  - [x] SubTask 14.3: `stats_service_test`（趋势计算 up/down/flat、上月为 0 场景）
  - [x] SubTask 14.4: `media_service_test`（mock 文件存储、10MB 限制、mime 白名单）
  - [x] SubTask 14.5: `post_service` 扩展测试（archive/related/read_time/toc 轻量 DTO）
  - [x] 验证：`go test ./...` 全绿，service 层覆盖率 72.2% ≥ 70% 目标
- [x] Task 15: 集成测试
  - [x] SubTask 15.1: `tag_repo` 集成测试（CRUD + 关联 + count + SyncPostTags，8 个用例）
  - [x] SubTask 15.2: `media_repo` 集成测试（CRUD + 排序 + 筛选，7 个用例）
  - [x] 验证：`go vet -tags=integration ./...` 通过；`go test ./internal/repository/...`（默认）全绿

## 阶段 6：文档与收尾（后端）

- [x] Task 16: 更新文档与决策日志
  - [x] SubTask 16.1: `implementation-notes/2026-07-26.md` 追加本阶段决策（C1-C17，含 Task 9c GORM 钩子方案）
  - [x] SubTask 16.2: grep 检查无 Trae 字样（排除 .trae/）
  - [x] 验证：决策日志完整；无 Trae 字样

## 阶段 7：前端实现（可与后端阶段 1-6 并行）

> 前端基于本 spec 的 API 契约开发，后端实现期间前端用 mock 数据。后端就绪后切换真实 API。

- [x] Task 17: 搭建前端工程骨架
  - [x] SubTask 17.1: 安装依赖（react-router-dom、axios 或 fetch 封装、prismjs 或 shiki 代码高亮）
  - [x] SubTask 17.2: 配置路由（13 个页面路由，含 404 兜底与 admin 路由守卫）
  - [x] SubTask 17.3: 封装 API client（按 spec 契约生成 TypeScript 类型 + 请求函数）
  - [x] SubTask 17.4: 实现 JWT 拦截器（登录态持久化、401 跳转登录）
  - [x] SubTask 17.5: 全局样式（design-spec.md 的 design tokens 落地到 CSS 变量、Geist Sans 字体加载、暗色模式切换）
  - [x] SubTask 17.6: 公共组件（SiteHeader、SiteFooter、ThemeToggle、PostCard、TagPill、Pagination、CodeBlock）
  - [x] 验证：`npm run dev` 启动，路由跳转正常，暗色模式切换正常
- [x] Task 18: 实现公开页面（8 个）
  - [x] SubTask 18.1: 首页（home-with-sidebar.html）— Hero + 文章列表 + 侧边栏（标签云 + 友链）
  - [x] SubTask 18.2: 文章详情（post-detail-enhanced.html）— 面包屑 + 标题 + 元信息 + 正文 + TOC + 阅读进度 + 相关文章 + 作者卡片
  - [x] SubTask 18.3: 归档页（archive.html）— 按年份分组列表
  - [x] SubTask 18.4: 标签云页（tags.html）— 全部标签云
  - [x] SubTask 18.5: 标签详情页（tag-detail.html）— 标签信息 + 该标签下文章列表
  - [x] SubTask 18.6: 搜索页（search.html）— 搜索框 + 热门搜索 + 结果列表（高亮）
  - [x] SubTask 18.7: 关于页（about.html）— 博主信息 + 内容段落
  - [x] SubTask 18.8: 404 页（404.html）— 大字 404 + 热门文章
  - [x] 验证：13 个页面还原原型图，响应式适配，暗色模式正常；tsc + build 通过
- [x] Task 19: 实现登录页
  - [x] SubTask 19.1: 登录页（login.html）— username/password 表单，提交后存 JWT 跳转后台
  - [x] 验证：登录成功跳转 /admin，失败显示错误提示；tsc 通过
- [x] Task 20: 实现后台页面（4 个）
  - [x] SubTask 20.1: 后台仪表盘（admin-dashboard.html）— 统计卡片 + 最近文章列表
  - [x] SubTask 20.2: 后台文章管理（admin-posts.html）— 列表 + 筛选（status/q/tag）+ 操作（编辑/删除）
  - [x] SubTask 20.3: 后台编辑器（admin-editor.html）— Markdown 编辑 + 预览 + 标签输入 + 媒体插入
  - [x] SubTask 20.4: 后台媒体库（admin-media.html）— 网格列表 + 上传 + 删除
  - [x] 验证：后台 4 个页面功能完整，CRUD 前端逻辑跑通；tsc + build 通过
- [x] Task 21: 前后端联调
  - [x] SubTask 21.1: API client 已对接真实后端契约（baseURL=/api，无 mock 层）
  - [x] SubTask 21.2: 前后端类型对齐（types/index.ts 与 spec DTO 一致，无契约不一致）
  - [x] SubTask 21.3: 路由配置齐全（13 个路由 + AdminGuard 守卫，App.tsx 验证通过）
  - [x] 验证：后端 `go build`/`go vet`/`go test` 全绿；前端 `tsc --noEmit`/`npm run build` 全绿；无 Trae 字样

# Task Dependencies

## 后端内部依赖
- Task 1 → Task 2/3（迁移先于模型与 Repository）
- Task 3 → Task 9b（缓存层基础设施依赖 Repository 与 Cache 接口）
- Task 9b → Task 4-9（各 service 的缓存读逻辑依赖 cacheLoader）
- Task 9b → Task 9c（钩子的 adapter 依赖 Cache 接口的 DeleteByPattern）
- Task 9c → Task 4-9（各 service 的缓存失效依赖钩子自动触发，service 层移除显式 Del）
- Task 3 → Task 4-9（Service 依赖 Repository）
- Task 4/5 → Task 10/11（Controller 依赖 Service）
- Task 10-12 → Task 13（装配依赖所有 Controller）
- Task 13 → Task 14/15（测试依赖装配）

## 前端内部依赖
- Task 17 → Task 18-20（骨架先于页面实现）
- Task 18-20 → Task 21（页面实现先于联调）

## 前后端跨端依赖
- Task 17（前端骨架）可与后端阶段 1-6 完全并行（用 mock 数据）
- Task 21（联调）依赖后端阶段 1-6 完成 + 前端 Task 18-20 完成

# 可并行任务

## 后端可并行
- Task 4（Tag）、Task 6（Search）、Task 7（Media）、Task 8（Stats）、Task 9（Site/Link）可并行
- Task 10 各子 controller 可并行实现
- Task 14 与 Task 15 可并行

## 前端可并行
- Task 18 各子页面可并行实现（依赖 Task 17 公共组件就绪）
- Task 20 各后台页面可并行实现

## 前后端可并行
- 后端阶段 1-6 与前端 Task 17-20 完全并行（前端用 mock）
- 联调（Task 21）是唯一必须串行的环节
