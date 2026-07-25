# 博客核心后端 Spec

> change-id: `blog-core-backend`
> 阶段：博客最基础骨架的后端实现（不含前端）

## Why

lexisflow 后端脚手架已完成（fx + 三层分层 + 健康检查），但还没有任何业务能力。本阶段目标：在已有地基上搭出**博客最小可运行骨架**——文章 CRUD、发布状态机、Markdown 预渲染、JWT 认证、Redis 缓存、数据库迁移、可观测的请求日志与统一错误处理。本阶段为后续所有业务（标签、评论、搜索、媒体等）奠定数据模型与代码组织范式。

## What Changes

### 新增能力
- **文章管理**：完整的 CRUD + 草稿/发布状态机；公开只读接口与管理员读写接口分离
- **JWT 认证**：管理员登录、token 签发、Bearer 中间件校验
- **Markdown 服务端预渲染**：入库时存储 markdown 原文 + 渲染后的 HTML
- **Redis 缓存**：文章详情按 slug 缓存，写入/删除时失效
- **数据库迁移**：引入 golang-migrate，SQL 文件版本化
- **可观测性**：请求日志中间件（zap）、统一错误响应、增强健康检查（DB + Redis ping）

### 不做（YAGNI，明确推迟）
- 标签 / 分类 / 评论 / 媒体上传 / 全文搜索
- 用户注册、多用户、角色权限（仅单个管理员）
- Token 刷新机制（本阶段 token 过期后重新登录）
- 前端实现
- 部署脚本、Dockerfile

### **BREAKING** 改动
- 无（脚手架阶段的 `/api/health` 接口保留并增强，响应体增加 db/redis 字段）

## Impact

- **Affected specs**: 无（首份业务 spec）
- **Affected code**:
  - `backend/internal/` 新增多个包（详见「仓库结构」）
  - `backend/internal/app/app.go` 装配链路大幅扩展
  - `backend/internal/config/config.go` 增加 JWT、缓存配置项
  - `backend/config/config.example.yaml` 同步增加配置项
  - `backend/internal/server/server.go` 健康检查路由注入新依赖
  - `backend/cmd/lexisflow/main.go` 无需改动（仍走 `app.Run`）
  - 新增 `backend/migrations/` 目录存放 SQL 迁移文件
  - `backend/go.mod` 增加 golang-jwt、goredis、gin-zap、gomarkdown、testcontainers、golang-migrate 依赖

## 仓库结构

新增/调整后的 `backend/` 目录组织（`★` 为本阶段新增）：

```
backend/
├── cmd/lexisflow/main.go              # 入口（无改动）
├── migrations/                         # ★ golang-migrate SQL 文件
│   ├── 000001_init_schema.up.sql
│   └── 000001_init_schema.down.sql
├── internal/
│   ├── app/app.go                      # 装配链路扩展
│   ├── config/config.go                # ★ 增加 JWT/Cache 配置项
│   ├── database/                       # ★ 数据库连接管理
│   │   ├── mysql.go                    #   GORM DB 构造 + 连接池
│   │   └── redis.go                    #   Redis client 构造
│   ├── auth/                           # ★ JWT 认证
│   │   ├── jwt.go                      #   token 签发/解析
│   │   └── middleware.go               #   gin Bearer 中间件
│   ├── middleware/                     # ★ 通用中间件
│   │   ├── logger.go                   #   请求日志（zap）
│   │   └── recovery.go                 #   panic 恢复 + 错误响应
│   ├── model/                          # ★ GORM 实体
│   │   ├── post.go                     #   Post 实体
│   │   └── user.go                     #   User 实体（管理员）
│   ├── repository/                     # 数据访问层
│   │   ├── post_repo.go                # ★ PostRepository
│   │   ├── user_repo.go                # ★ UserRepository
│   │   └── doc.go                      #   保留
│   ├── service/                        # 业务逻辑层
│   │   ├── post_service.go             # ★ PostService（含缓存逻辑）
│   │   ├── markdown.go                 # ★ Markdown 渲染封装
│   │   ├── auth_service.go             # ★ 登录、密码校验、token 签发
│   │   ├── cache.go                    # ★ 缓存接口 + Redis 实现
│   │   └── health_service.go           #   扩展为 DB + Redis ping
│   ├── controller/                     # HTTP 入口层
│   │   ├── post_controller.go          # ★ 文章接口
│   │   ├── auth_controller.go          # ★ 登录接口
│   │   └── health_controller.go        #   扩展响应字段
│   ├── router/router.go                # ★ 路由分组（public/admin）
│   ├── server/server.go                #   注入新依赖
│   └── httpx/                          # ★ HTTP 工具包
│       ├── response.go                 #   统一响应封装
│       ├── errors.go                   #   错误码 + AppError
│       └── pagination.go               #   分页参数解析 + 响应
├── config/config.example.yaml          # ★ 同步新增配置
└── go.mod
```

## 数据模型

### `posts` 表

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `id` | BIGINT UNSIGNED | PK, AUTO_INCREMENT | |
| `slug` | VARCHAR(200) | UNIQUE, NOT NULL | URL 友好标识，用于公开访问 |
| `title` | VARCHAR(200) | NOT NULL | |
| `summary` | VARCHAR(500) | | 摘要，列表展示用 |
| `content_markdown` | MEDIUMTEXT | NOT NULL | Markdown 原文 |
| `content_html` | MEDIUMTEXT | NOT NULL | 服务端预渲染的 HTML |
| `status` | VARCHAR(20) | NOT NULL, DEFAULT 'draft' | `draft` \| `published` |
| `published_at` | DATETIME | NULL | 发布时间，status=published 时非空 |
| `created_at` | DATETIME | NOT NULL | |
| `updated_at` | DATETIME | NOT NULL | |

索引：
- UNIQUE(`slug`) — 公开详情按 slug 查询
- INDEX(`status`, `published_at` DESC) — 公开列表按发布时间倒序
- INDEX(`status`, `updated_at` DESC) — 管理列表按更新时间倒序

### `users` 表

| 字段 | 类型 | 约束 | 说明 |
|------|------|------|------|
| `id` | BIGINT UNSIGNED | PK, AUTO_INCREMENT | |
| `username` | VARCHAR(50) | UNIQUE, NOT NULL | |
| `password_hash` | VARCHAR(255) | NOT NULL | bcrypt 哈希 |
| `created_at` | DATETIME | NOT NULL | |
| `updated_at` | DATETIME | NOT NULL | |

索引：UNIQUE(`username`)

## API 设计

### 认证

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| POST | `/api/auth/login` | 无 | 校验用户名密码，返回 JWT |

**请求**：`{"username": "...", "password": "..."}`
**响应**：`{"token": "...", "expires_at": "2026-07-25T12:00:00Z"}`

### 文章 — 公开只读

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| GET | `/api/posts` | 无 | 已发布文章列表，分页 |
| GET | `/api/posts/:slug` | 无 | 已发布文章详情（走缓存） |

### 文章 — 管理员

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| GET | `/api/admin/posts` | JWT | 全部文章列表（含草稿），可按 status 过滤 |
| GET | `/api/admin/posts/:id` | JWT | 单篇详情（含草稿） |
| POST | `/api/admin/posts` | JWT | 创建 |
| PUT | `/api/admin/posts/:id` | JWT | 更新 |
| DELETE | `/api/admin/posts/:id` | JWT | 删除 |

### 健康检查

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| GET | `/api/health` | 无 | 返回 `{"status": "ok", "db": "ok", "redis": "ok"}` |

## 关键决策（由 owner 已确认或浮浮酱推荐待 owner 审阅）

### D1. 数据库迁移：golang-migrate（owner 已确认）
- 使用独立 SQL 文件，up/down 成对
- 迁移文件路径：`backend/migrations/`
- 启动时**不自动迁移**，需手动执行 `make migrate-up`
- 理由：生产环境迁移必须可控，自动迁移有风险

### D2. 认证：JWT + 单管理员（owner 已确认）
- `users` 表存储管理员账户
- 启动时若 `users` 表为空，从环境变量 `LEXISFLOW_ADMIN_USERNAME` / `LEXISFLOW_ADMIN_PASSWORD` 读取并初始化一条记录
- 密码用 bcrypt 哈希（cost=10）
- JWT 用 HS256，密钥从配置读取，过期时间默认 24h
- 不做 token 刷新（YAGNI）

### D3. Markdown：服务端预渲染存储（owner 已确认）
- 入库时调用渲染库将 markdown 转为 HTML，两个字段都存
- 渲染库选 `github.com/gomarkdown/markdown`，支持 GFM、代码高亮（pygments 风格）
- 编辑时重新渲染并更新 `content_html`
- 读取时零 CPU 开销，适合 1.9GB VPS

### D4. 缓存：文章详情走 Redis（owner 倾向需要）
- 缓存 key：`post:slug:{slug}`，value 为完整 Post JSON
- TTL 默认 1 小时
- 命中：直接返回缓存
- 未命中：查 DB → 写缓存 → 返回
- 失效：文章更新/删除时主动删除 key
- **只缓存公开详情**，列表不缓存（分页参数组合多，命中率低）
- 缓存层用接口抽象（`Cache` interface），便于测试 mock

### D5. 测试：单元 + testcontainers-go（owner 已确认）
- service 层：mock repository / cache，纯单元测试
- repository 层：testcontainers-go 启动真实 MySQL 8.0 跑集成测试
- 测试用 build tag 隔离：`//go:build integration` 标记集成测试，默认 `go test` 不跑
- 跑集成测试：`go test -tags=integration ./...`

### D6. 错误响应格式（浮浮酱推荐）
统一 JSON 结构：
```json
{
  "error": {
    "code": "POST_NOT_FOUND",
    "message": "post not found"
  }
}
```
HTTP 状态码与业务错误码映射：
- 400 → `INVALID_REQUEST`（参数校验失败）
- 401 → `UNAUTHORIZED`
- 404 → `XXX_NOT_FOUND`
- 409 → `XXX_ALREADY_EXISTS`（如 slug 冲突）
- 500 → `INTERNAL_ERROR`

### D7. 分页（浮浮酱推荐）
- 请求参数：`?page=1&page_size=20`，最大 page_size=100
- 响应结构：
```json
{
  "data": [...],
  "pagination": {
    "page": 1,
    "page_size": 20,
    "total": 150
  }
}
```
- 用 offset/limit（博客文章量级不会到百万级，cursor 分页 YAGNI）

### D8. 启动时不自动迁移、不自动建 admin 用户（浮浮酱推荐）
- 迁移：`make migrate-up` 手动执行
- admin 用户：启动时若 users 表为空才初始化（非空则跳过，避免覆盖已有配置）
- 理由：减少启动副作用，让运维对环境变化有明确控制

## ADDED Requirements

### Requirement: 文章管理
系统 SHALL 提供文章 CRUD 接口，支持草稿/发布状态机，公开接口与管理员接口分离。

#### Scenario: 创建草稿文章
- **WHEN** 管理员 POST `/api/admin/posts`，body 含 title、content_markdown、status=draft
- **THEN** 系统创建文章，slug 自动生成且唯一，content_html 由 markdown 渲染，published_at 为空
- **AND** 返回 201 + 文章完整字段

#### Scenario: 发布文章
- **WHEN** 管理员 PUT `/api/admin/posts/:id`，body 含 status=published
- **THEN** 系统更新 status 为 published，published_at 设为当前时间（若原本为空）
- **AND** 失效该文章的缓存

#### Scenario: slug 冲突
- **WHEN** 创建/更新文章时 slug 与已有文章冲突
- **THEN** 返回 409 + `POST_SLUG_CONFLICT`

#### Scenario: 公开列表只返回已发布文章
- **WHEN** 任意用户 GET `/api/posts`
- **THEN** 仅返回 status=published 的文章，按 published_at 倒序
- **AND** 响应包含分页信息

#### Scenario: 公开详情走缓存
- **WHEN** 任意用户 GET `/api/posts/:slug`
- **THEN** 先查 Redis 缓存，命中则直接返回
- **AND** 未命中则查 DB，写入缓存后返回

#### Scenario: 公开详情访问草稿
- **WHEN** 任意用户 GET `/api/posts/:slug`，该 slug 对应文章为 draft
- **THEN** 返回 404 + `POST_NOT_FOUND`

### Requirement: JWT 认证
系统 SHALL 通过 JWT 保护管理员接口，提供登录接口签发 token。

#### Scenario: 登录成功
- **WHEN** 用户 POST `/api/auth/login`，username/password 正确
- **THEN** 返回 JWT token + 过期时间

#### Scenario: 登录失败
- **WHEN** 用户 POST `/api/auth/login`，password 错误
- **THEN** 返回 401 + `INVALID_CREDENTIALS`

#### Scenario: 无 token 访问管理员接口
- **WHEN** 请求 `/api/admin/*` 未携带 Authorization 头
- **THEN** 返回 401 + `UNAUTHORIZED`

#### Scenario: token 过期
- **WHEN** 请求携带的 JWT 已过期
- **THEN** 返回 401 + `TOKEN_EXPIRED`

### Requirement: Markdown 服务端预渲染
系统 SHALL 在文章写入时将 markdown 渲染为 HTML 并存储。

#### Scenario: 创建文章时渲染
- **WHEN** 管理员创建文章，传入 content_markdown
- **THEN** 系统调用 markdown 渲染器生成 content_html，两者一同入库

#### Scenario: 更新文章时重新渲染
- **WHEN** 管理员更新 content_markdown
- **THEN** 系统重新渲染 content_html 并同步更新

### Requirement: Redis 缓存
系统 SHALL 缓存已发布文章详情，写入/删除时主动失效。

#### Scenario: 缓存命中
- **WHEN** GET `/api/posts/:slug`，Redis 中存在该 key
- **THEN** 直接反序列化返回，不查 DB

#### Scenario: 缓存未命中
- **WHEN** GET `/api/posts/:slug`，Redis 中无 key
- **THEN** 查 DB 得到结果后写入 Redis（TTL 1h），再返回

#### Scenario: 缓存失效
- **WHEN** 文章被更新或删除
- **THEN** 主动删除对应缓存 key

### Requirement: 数据库迁移
系统 SHALL 通过 golang-migrate 管理 schema 变更，迁移文件版本化存放于 `backend/migrations/`。

#### Scenario: 应用迁移
- **WHEN** 执行 `make migrate-up`
- **THEN** 所有未应用的 up 迁移按顺序执行

#### Scenario: 回滚迁移
- **WHEN** 执行 `make migrate-down`
- **THEN** 最近一次迁移的 down 文件执行

### Requirement: 可观测性
系统 SHALL 对所有 HTTP 请求记录结构化日志，统一错误响应格式。

#### Scenario: 请求日志
- **WHEN** 任意 HTTP 请求到达
- **THEN** 记录 method、path、status、latency、client_ip（zap 字段）

#### Scenario: panic 恢复
- **WHEN** handler 中发生 panic
- **THEN** 记录错误堆栈，返回 500 + `INTERNAL_ERROR`，进程不退出

#### Scenario: 健康检查
- **WHEN** GET `/api/health`
- **THEN** 返回 `{"status":"ok","db":"ok","redis":"ok"}`，DB 或 Redis 异常时对应字段为 `"fail"`

## MODIFIED Requirements

### Requirement: 健康检查（脚手架阶段已有）
扩展原 `/api/health` 响应：从 `{"status":"ok"}` 扩展为 `{"status":"ok","db":"ok","redis":"ok"}`。status 字段在 db/redis 任一异常时为 `"degraded"`。
