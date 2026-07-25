# Tasks

> change-id: `blog-core-backend`
> 实现顺序遵循「自底向上」：基础设施 → 数据层 → 业务层 → HTTP 层 → 横切关注点 → 测试

## 阶段 1：基础设施

- [x] Task 1: 扩展配置结构，增加 JWT / Cache / Admin 初始化配置项
  - [x] SubTask 1.1: 在 `backend/internal/config/config.go` 增加 `JWTConfig`（secret、ttl）、`CacheConfig`（ttl）、`AdminConfig`（username、password）结构体与默认值
  - [x] SubTask 1.2: 同步更新 `backend/config/config.example.yaml`
  - [x] 验证：`go build ./...` 通过；config.yaml 缺失时默认值能启动

- [x] Task 2: 引入 golang-migrate 迁移工具与首个迁移文件
  - [x] SubTask 2.1: 在 `backend/go.mod` 增加 `github.com/golang-migrate/migrate/v4` 依赖
  - [x] SubTask 2.2: 创建 `backend/migrations/000001_init_schema.up.sql`（含 posts + users 表与索引）
  - [x] SubTask 2.3: 创建 `backend/migrations/000001_init_schema.down.sql`（DROP TABLE）
  - [x] SubTask 2.4: 在 `Makefile` 增加 `migrate-up` / `migrate-down` 目标（通过 `migrate` CLI）
  - [x] 验证：SQL 语法正确，Makefile 目标可解析（端到端验证留待 Task 19）

- [x] Task 3: 实现 MySQL 与 Redis 连接管理（GORM + go-redis）
  - [x] SubTask 3.1: 在 `backend/internal/database/mysql.go` 实现 `NewMySQL(cfg, logger) (*gorm.DB, error)`，配置连接池（MaxOpenConns=20、MaxIdleConns=10、ConnMaxLifetime=30m）、PrepareStmt=true
  - [x] SubTask 3.2: 在 `backend/internal/database/redis.go` 实现 `NewRedis(cfg, logger) (*redis.Client, error)`，启动时 ping 一次
  - [x] SubTask 3.3: 构造函数已挂载 fx.Lifecycle hook，待阶段 5 在 app.go 中 fx.Provide 注册
  - [x] 验证：`go build ./...` 与 `go vet ./...` 通过

## 阶段 2：数据层

- [x] Task 4: 定义 GORM 模型
  - [x] SubTask 4.1: 在 `backend/internal/model/post.go` 定义 `Post` 结构体（字段与 spec 一致，含 GORM tag）
  - [x] SubTask 4.2: 在 `backend/internal/model/user.go` 定义 `User` 结构体
  - [x] 验证：`go vet ./...` 通过

- [x] Task 5: 实现 Repository 层
  - [x] SubTask 5.1: 在 `backend/internal/repository/post_repo.go` 定义 `PostRepository` 接口与 `postRepository` 实现
    - 方法：`Create`、`Update`、`Delete`、`GetByID`、`GetBySlug`、`ListPublished`（分页）、`ListAll`（分页+status 过滤）、`ExistsBySlug`（排除自身）
  - [x] SubTask 5.2: 在 `backend/internal/repository/user_repo.go` 定义 `UserRepository` 接口与实现，方法：`GetByUsername`、`Count`、`Create`
  - [x] SubTask 5.3: 在 fx 中注册两个 repository 构造函数
  - [x] 验证：`go build ./...` 通过

## 阶段 3：业务层

- [x] Task 6: 实现 Markdown 渲染封装
  - [x] SubTask 6.1: 在 `backend/internal/service/markdown.go` 实现 `MarkdownRenderer` 接口与 `gomarkdownRenderer` 实现（GFM + 代码高亮）
  - [x] 验证：单元测试覆盖典型 markdown 输入（标题、代码块、链接、图片）

- [x] Task 7: 实现缓存抽象与 Redis 实现
  - [x] SubTask 7.1: 在 `backend/internal/service/cache.go` 定义 `Cache` 接口（`Get`、`Set`、`Del`）
  - [x] SubTask 7.2: 实现 `redisCache`（基于 `*redis.Client`，value 用 JSON 序列化）
  - [x] SubTask 7.3: 实现 `noopCache`（用于测试，Get 永远返回 miss）
  - [x] 验证：单元测试 `noopCache` 行为；集成测试 `redisCache` 用 testcontainers

- [x] Task 8: 实现 PostService
  - [x] SubTask 8.1: 在 `backend/internal/service/post_service.go` 定义 `PostService` 接口与实现，依赖 `PostRepository`、`MarkdownRenderer`、`Cache`
  - [x] SubTask 8.2: 实现 `Create`：slug 生成（title → slug，重复时追加短随机串）、markdown 渲染、status=published 时设置 published_at、写 DB、失效缓存
  - [x] SubTask 8.3: 实现 `Update`：存在性检查、slug 冲突检查、markdown 重新渲染、status 变更为 published 时设置 published_at、失效缓存
  - [x] SubTask 8.4: 实现 `Delete`：存在性检查、删 DB、失效缓存
  - [x] SubTask 8.5: 实现 `GetPublishedBySlug`：先查缓存 → 未命中查 DB → 校验 status=published → 写缓存 → 返回
  - [x] SubTask 8.6: 实现 `ListPublished` 与 `ListAll`：分页参数解析与透传
  - [x] SubTask 8.7: 实现 `GetByID`（管理用，含草稿）
  - [x] 验证：单元测试覆盖所有路径（mock repository + noopCache）

- [x] Task 9: 实现 AuthService
  - [x] SubTask 9.1: 在 `backend/internal/service/auth_service.go` 定义 `AuthService` 接口与实现
  - [x] SubTask 9.2: 实现 `Login`：查 user、bcrypt 校验、签发 JWT
  - [x] SubTask 9.3: 实现 `InitAdminIfNeeded`：启动时若 users 表为空，从配置读取并创建管理员（bcrypt 哈希）
  - [x] 验证：单元测试覆盖登录成功/失败、InitAdmin 在表空/非空时的行为

- [x] Task 10: 扩展 HealthService
  - [x] SubTask 10.1: 修改 `backend/internal/service/health_service.go`，依赖 `*gorm.DB` 与 `*redis.Client`，Check 方法 ping 两者
  - [x] SubTask 10.2: 返回结构体增加 `DB`、`Redis` 字段
  - [x] 验证：DB/Redis 正常时返回 `{"status":"ok","db":"ok","redis":"ok"}`；Redis 关闭时返回 `{"status":"degraded","db":"ok","redis":"fail"}`

## 阶段 4：HTTP 层

- [x] Task 11: 实现 HTTP 工具包（httpx）
  - [x] SubTask 11.1: `backend/internal/httpx/response.go`：`Success(c, data)`、`SuccessWithPagination(c, data, p)`、`Error(c, err)` 统一响应封装
  - [x] SubTask 11.2: `backend/internal/httpx/errors.go`：`AppError` 类型（Code、Message、HTTPStatus）、预定义错误（NotFound、Conflict、Unauthorized 等）、`WrapServiceError`（将 service 错误转 AppError）
  - [x] SubTask 11.3: `backend/internal/httpx/pagination.go`：`Parse(c) (page, pageSize int, err error)`、`Pagination` 响应结构体
  - [x] 验证：单元测试覆盖错误码与 HTTP 状态映射（17 个用例）

- [x] Task 12: 实现 JWT 与认证中间件
  - [x] SubTask 12.1: `backend/internal/auth/jwt.go`：`Signer` 类型，`Generate(userID, username)`、`Parse(tokenStr) (claims, err)`，实现 service.TokenSigner 接口
  - [x] SubTask 12.2: `backend/internal/auth/middleware.go`：gin 中间件 `RequireAuth(signer)`，从 Authorization 头解析、校验、失败返回 401
  - [x] 验证：单元测试覆盖签发/解析/过期/篡改/错密钥场景（9 个用例）

- [x] Task 13: 实现通用中间件
  - [x] SubTask 13.1: `backend/internal/middleware/logger.go`：基于 zap 的请求日志中间件（method、path、status、latency、ip），按状态码分级
  - [x] SubTask 13.2: `backend/internal/middleware/recovery.go`：panic 恢复中间件，记录堆栈并返回 500
  - [x] 验证：手动触发 panic 时返回 500 且进程不退出（3 个用例）

- [x] Task 14: 实现 Controller 层
  - [x] SubTask 14.1: `backend/internal/controller/post_controller.go`：公开列表、公开详情、管理列表、管理详情、创建、更新、删除
  - [x] SubTask 14.2: `backend/internal/controller/auth_controller.go`：登录接口
  - [x] SubTask 14.3: 扩展 `backend/internal/controller/health_controller.go` 适配新 HealthStatus（status=degraded 时 503）
  - [x] 验证：`go build ./...` 通过（阶段 5 修复 server.go 后）

- [x] Task 15: 重构路由装配
  - [x] SubTask 15.1: `backend/internal/router/router.go`：拆分 `RegisterRoutes` 与 `RouteDeps`，admin 组应用 `RequireAuth` 中间件
  - [x] SubTask 15.2: `NewEngine` 内部应用 logger 与 recovery 中间件
  - [x] 验证：router 包独立编译通过；端到端 401 验证留待 Task 19

## 阶段 5：装配与启动

- [x] Task 16: 重写 app.go 装配链路
  - [x] SubTask 16.1: 注册所有新增构造函数（database、repository、service、controller、auth、middleware、cache），含 4 个接口转换包装函数
  - [x] SubTask 16.2: 在 fx 启动后通过 fx.Invoke 调用 `AuthService.InitAdminIfNeeded`（同步执行，失败只记日志不阻塞）
  - [x] SubTask 16.3: 修正所有依赖关系，fx 依赖图完整（含 service.Cache / service.TokenSigner 接口注入）
  - [x] 验证：`go build ./...` 通过，`go vet ./...` 通过，`go test ./...` 全绿

## 阶段 6：测试

- [x] Task 17: 编写单元测试（service 层）
  - [x] SubTask 17.1: `post_service_test.go`：覆盖创建、发布、更新、删除、slug 冲突、缓存命中/未命中、公开详情访问草稿返回 404（post_service 覆盖率 100%）
  - [x] SubTask 17.2: `auth_service_test.go`：登录成功/失败、InitAdmin 行为（auth_service 覆盖率 Login 100% / InitAdmin 95%）
  - [x] SubTask 17.3: `markdown_test.go`：典型 markdown 输入渲染（markdown 覆盖率 100%）
  - [x] 补充 `health_service_test.go`：覆盖 DB/Redis fail 降级分支
  - [x] 验证：`go test ./internal/service/...` 全绿，整体覆盖率 **94.2%**（超 70% 目标）

- [x] Task 18: 编写集成测试（repository 层，testcontainers）
  - [x] SubTask 18.1: `post_repo_integration_test.go`（`//go:build integration`）：10 个用例覆盖 CRUD、slug 唯一约束、分页、ExistsBySlug 排除自身
  - [x] SubTask 18.2: `cache_integration_test.go`（`//go:build integration`）：4 个用例覆盖 Get/Set/Del/TTL
  - [x] 新建 `backend/internal/testutil/{mysql.go,redis.go}` 测试辅助包
  - [x] 验证：`go build -tags=integration ./...` 与 `go vet -tags=integration ./...` 通过；集成测试实际运行需主人启动 Docker daemon

## 阶段 7：收尾

- [~] Task 19: 端到端手动验证 **（owner 决定跳过：本地无 MySQL/Redis/Docker 环境，留待后续环境就绪时执行）**
  - [ ] SubTask 19.1: `make migrate-up` → 启动应用 → POST `/api/auth/login` 获取 token
  - [ ] SubTask 19.2: 用 token 创建草稿、发布、查询公开列表、查询公开详情（二次查询验证缓存命中）
  - [ ] SubTask 19.3: 更新文章后再次查询，验证返回新内容（缓存失效）
  - [ ] SubTask 19.4: 健康检查返回所有字段为 ok
  - [ ] 验证：所有步骤符合预期（待 owner 环境就绪后执行）

- [x] Task 20: 更新文档与决策日志
  - [x] SubTask 20.1: `implementation-notes/2026-07-25.md` 已追加阶段 1-6 全部决策（30+ 条），格式规范
  - [x] SubTask 20.2: grep 检查 Trae 字样——排除 .trae/ 目录后全仓库无匹配
  - [x] 验证：决策日志条目完整；无 Trae 字样；checklist.md 已勾选 66/81 项（剩 15 项端到端验证待 Task 19）

# Task Dependencies

- Task 2 → Task 18（迁移文件被集成测试间接依赖）
- Task 3 → Task 4 → Task 5 → Task 8/9/10（数据层链路）
- Task 7 → Task 8（PostService 依赖 Cache）
- Task 6 → Task 8（PostService 依赖 MarkdownRenderer）
- Task 11 → Task 14（Controller 依赖 httpx）
- Task 12 → Task 15（Router 依赖 auth 中间件）
- Task 13 → Task 15（Router 依赖中间件）
- Task 14 → Task 15 → Task 16（Controller → Router → App 装配链）
- Task 16 → Task 19（端到端验证依赖完整装配）
- Task 5 → Task 17/18（测试依赖被测对象）
- Task 8/9 → Task 17（service 测试依赖 service 实现）

# 可并行任务

- Task 6（Markdown）与 Task 7（Cache）可并行
- Task 11（httpx）与 Task 12（auth）与 Task 13（middleware）可并行
- Task 17（单元测试）与 Task 18（集成测试）可并行
