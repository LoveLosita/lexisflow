# Checklist

> change-id: `blog-core-backend`
> 验收检查清单，每完成一项打勾。所有项必须通过才算阶段完成。

## 配置与基础设施

- [x] config.go 新增 JWTConfig / CacheConfig / AdminConfig，默认值合理
- [x] config.example.yaml 同步更新，所有新增字段有注释说明
- [x] config.yaml 缺失时应用仍能启动（默认值兜底）
- [x] golang-migrate 已引入，`make migrate-up` / `make migrate-down` 可用
- [x] migrations/000001_init_schema.up.sql 建表结构与 spec 数据模型完全一致
- [x] migrations/000001_init_schema.down.sql 可干净回滚
- [x] MySQL 连接池配置（MaxOpenConns=20、MaxIdleConns=10、ConnMaxLifetime=30m、PrepareStmt=true）
- [x] Redis client 启动时 ping 一次，失败则应用退出
- [x] fx 中 *gorm.DB 与 *redis.Client 注册含生命周期 hook，优雅关闭时连接关闭

## 数据模型

- [x] Post 模型字段、类型、GORM tag 与 spec 完全一致
- [x] User 模型字段、类型、GORM tag 与 spec 完全一致
- [x] 唯一索引（slug、username）已声明
- [x] 复合索引（status+published_at、status+updated_at）已声明

## Repository 层

- [x] PostRepository 接口包含 spec 列出的所有方法
- [x] UserRepository 接口包含 spec 列出的所有方法
- [x] repository 实现不泄漏 GORM 类型到接口（依赖方向正确）
- [x] ExistsBySlug 支持排除自身 ID（更新时用）

## Service 层

- [x] MarkdownRenderer 接口与实现分离，便于测试替换
- [x] Cache 接口含 Get/Set/Del，有 redis 与 noop 两个实现
- [x] PostService.Create 自动生成 slug，冲突时追加随机串
- [x] PostService.Create 调用 Markdown 渲染并存储 content_html
- [x] PostService.Update 在 markdown 变更时重新渲染
- [x] PostService.Update/Status 变更为 published 时设置 published_at
- [x] PostService.Update/Delete 失效缓存
- [x] PostService.GetPublishedBySlug 走缓存（命中直接返回，未命中查 DB 写缓存）
- [x] PostService.GetPublishedBySlug 对 draft 文章返回 Not Found
- [x] PostService 分页参数透传正确
- [x] AuthService.Login 用 bcrypt 校验密码
- [x] AuthService.Login 签发 JWT（HS256，含 userID/username/exp）
- [x] AuthService.InitAdminIfNeeded 表空时创建、非空时跳过
- [x] HealthService.Check ping DB 与 Redis，返回扩展字段

## HTTP 层

- [x] httpx.response 统一成功响应格式
- [x] httpx.response 统一分页响应格式（data + pagination）
- [x] httpx.errors 定义 AppError 与预定义错误码
- [x] httpx.errors HTTP 状态码与业务错误码映射与 spec 一致
- [x] httpx.pagination 解析 page/page_size，page_size 上限 100
- [x] auth.jwt.Signer.Generate 签发 token
- [x] auth.jwt.Signer.Parse 解析并校验签名与过期
- [x] auth.middleware.RequireAuth 从 Authorization 头解析 Bearer token
- [x] auth.middleware.RequireAuth 失败时返回 401 + UNAUTHORIZED / TOKEN_EXPIRED
- [x] middleware.logger 记录 method/path/status/latency/ip
- [x] middleware.recovery 捕获 panic 返回 500，进程不退出
- [x] controller.post 实现公开与管理所有接口
- [x] controller.auth 实现 /api/auth/login
- [x] controller.health 返回扩展字段
- [x] router 拆分 public/admin 组，admin 组应用 RequireAuth
- [x] router 应用 logger + recovery 到所有路由

## 装配

- [x] app.go 注册所有新增构造函数
- [x] app.go 启动后调用 InitAdminIfNeeded
- [x] fx 依赖图完整，启动时无 missing dependency 错误
- [x] 应用启动监听 8080，停止时优雅关闭所有连接

## 测试

- [x] service 层单元测试覆盖率 ≥ 70%（核心路径全覆盖）
- [x] post_service_test 覆盖创建/发布/更新/删除/slug 冲突/缓存命中/缓存未命中/访问草稿 404
- [x] auth_service_test 覆盖登录成功/失败/InitAdmin 表空/表非空
- [x] markdown_test 覆盖标题/代码块/链接/图片
- [x] 集成测试用 `//go:build integration` 标签隔离
- [x] post_repo 集成测试用 testcontainers MySQL，验证 CRUD/唯一约束/分页
- [x] cache 集成测试用 testcontainers Redis，验证 Get/Set/Del
- [x] `go test ./...` 默认不跑集成测试，全绿
- [x] `go test -tags=integration ./...` 在有 Docker 环境下全绿

## 端到端验证

- [ ] `make migrate-up` 建表成功
- [ ] 应用启动后 InitAdmin 创建管理员
- [ ] POST /api/auth/login 返回 JWT
- [ ] POST /api/admin/posts 创建草稿返回 201
- [ ] PUT /api/admin/posts/:id 发布文章，published_at 非空
- [ ] GET /api/posts 公开列表只返回已发布文章
- [ ] GET /api/posts/:slug 公开详情首次查询走 DB
- [ ] GET /api/posts/:slug 二次查询走缓存（日志可见）
- [ ] PUT /api/admin/posts/:id 更新后缓存失效，再查返回新内容
- [ ] DELETE /api/admin/posts/:id 删除后 GET /api/posts/:slug 返回 404
- [ ] GET /api/posts/:slug 访问 draft 文章返回 404
- [ ] 未带 token 访问 /api/admin/posts 返回 401
- [ ] 过期 token 访问 /api/admin/posts 返回 401 + TOKEN_EXPIRED
- [ ] GET /api/health 返回 {"status":"ok","db":"ok","redis":"ok"}
- [ ] Redis 关闭后 GET /api/health 返回 redis=fail, status=degraded

## 可观测性

- [x] 每个 HTTP 请求都有一条 zap 日志（method/path/status/latency/ip）
- [x] handler panic 被捕获，记录堆栈，返回 500
- [x] 错误响应统一格式 {"error":{"code":"...","message":"..."}}

## 文档与规范

- [x] implementation-notes/2026-07-25.md 追加本阶段所有替 owner 拍板的决策
- [x] grep 检查全仓库无 Trae 字样（node_modules 除外）
- [x] AGENTS.md 已阅读并遵守
