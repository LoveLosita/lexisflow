# Docker 化部署 Spec

> change-id: `docker-deploy`
> 阶段：将 lexisflow 后端容器化，支持在低配（1.9GB）国内 VPS 上自部署

## Why

blog-core-backend 已完成后端实现，但部署仍是手动操作（scp 二进制 + systemd）。主人希望：**给服务器一个代码仓库 + 配好镜像源，服务器能自己完成部署**。本阶段目标：用 Docker Compose 把 MySQL + Redis + Go 应用 + migrate 全部容器化，在 1.9GB 内存的国内 VPS 上可稳定运行，并配套内存限制、健康检查、一键启停能力。

## What Changes

### 新增能力
- **Docker 化**：Go 应用多阶段构建 Dockerfile（builder 阶段用 golang:1.26-alpine，最终镜像基于 alpine + ca-certificates）
- **Docker Compose 编排**：app + mysql + redis + migrate 四个服务，含依赖关系与资源限制
- **国内镜像源**：daemon.json 配置阿里云 registry mirror + Dockerfile 用阿里云 Go module proxy
- **配置管理**：`.env.example` + `.env`（gitignore），docker-compose 通过 env_file 注入
- **migrate 容器化**：用 migrate/migrate 官方镜像跑一次性容器，depends_on mysql healthy
- **内存限制**：每个服务配 `mem_limit`，保证总占用 < 1.4GB，给系统留 ≥500MB
- **健康检查**：mysql/redis/app 都配 healthcheck，app 依赖 mysql/redis healthy 才启动
- **一键部署脚本**：`deploy.sh` 拉代码 + 设置镜像源 + docker compose up

### 不做（YAGNI）
- Kubernetes / Docker Swarm
- CI/CD 流水线（主人手动 git push + 服务器 git pull 即可）
- HTTPS / 反向代理（留给后续 nginx 或 caddy 阶段）
- 监控 / 日志聚合（Prometheus / Loki 等）
- 数据备份脚本（留给后续运维阶段）
- 多环境（staging/production）配置分离

### **BREAKING** 改动
- 无。本阶段只新增 Docker 相关文件，不改 backend/ 下的任何业务代码。

## Impact

- **Affected specs**: 无（独立于 blog-core-backend 的部署 spec）
- **Affected code**:
  - 新增 `Dockerfile`（项目根目录，monorepo 顶层）
  - 新增 `docker-compose.yml`（项目根目录）
  - 新增 `.dockerignore`
  - 新增 `.env.example`、`.env`（.env 不入版本控制）
  - 新增 `docker/mysql/my.cnf`（内存优化配置）
  - 新增 `docker/redis/redis.conf`（内存优化配置）
  - 新增 `deploy/deploy.sh`（一键部署脚本）
  - 新增 `deploy/daemon.json.example`（Docker registry mirror 配置示例）
  - 新增 `deploy/README.md`（部署文档）
  - 新增 `.gitignore` 条目：`.env`
  - **不改** backend/ 任何代码
  - **不改** frontend/ 任何代码

## 关键决策（由 owner 已确认或浮浮酱推荐待 owner 审阅）

### D1. 镜像源：阿里云 registry mirror（owner 已确认）
- daemon.json 配置阿里云个人加速器地址
- Dockerfile 内 `GOPROXY=https://goproxy.cn,direct`（七牛云 Go module proxy，国内最快）
- 镜像基础：`golang:1.26-alpine`、`mysql:8.0`、`redis:7-alpine`、`migrate/migrate`
- 这些镜像都通过阿里云 mirror 拉取

### D2. Go 应用镜像：服务器多阶段构建（owner 已确认）
- Dockerfile 用多阶段构建：
  - Stage 1 (builder)：`golang:1.26-alpine` + `GOPROXY=https://goproxy.cn,direct` + `go build`
  - Stage 2 (runtime)：`alpine:latest` + `ca-certificates` + 复制二进制
- 最终镜像预期 <30MB（alpine ~7MB + 二进制 ~20MB + ca-certs）
- **不优化为 scratch**：alpine 提供 sh 方便排查，多 5MB 可接受

### D3. Migrate：一次性容器（owner 已确认）
- docker-compose 里定义 `migrate` 服务，用 `migrate/migrate` 官方镜像
- `depends_on: mysql (condition: service_healthy)`
- 命令：`-path /migrations -database mysql://... up`
- 挂载 `backend/migrations` 到 `/migrations`
- `restart: "no"`（执行完即退出，失败不重启避免循环）
- **不违背 blog-core-backend spec D1**：仍是手动触发，只是容器化执行
- 部署流程：`docker compose up migrate` → `docker compose up -d app`

### D4. 配置管理：.env + env_file（owner 已确认）
- `.env.example` 入版本控制，列出所有必需变量
- `.env` 不入版本控制（gitignore），由主人手动填写
- docker-compose.yml 用 `env_file: .env` 引入
- Go 应用通过 viper 的环境变量机制（`LEXISFLOW_` 前缀）自动读取
- **config.yaml 不再需要**：所有配置走环境变量

### D5. 内存限制（浮浮酱推荐，针对 1.9GB 机器）
| 服务 | mem_limit | 配置说明 |
|------|-----------|---------|
| mysql | 512MB | `innodb_buffer_pool_size=128M`、`max_connections=50`、`performance_schema=OFF` |
| redis | 128MB | `maxmemory 64mb`、`maxmemory-policy allkeys-lru` |
| app | 256MB | Go runtime 默认 GOGC=100，可后续调优 |
| migrate | 128MB | 一次性容器，执行完释放 |
| **合计上限** | **1024MB** | 系统预留 ~900MB |

- mysql 8.0 默认 `innodb_buffer_pool_size=128M` 但 `performance_schema` 默认开（吃 100MB+），必须关
- redis 7 默认无 maxmemory，必须配置
- 留 900MB 给系统 + Docker daemon + page cache，足够

### D6. 网络与端口（浮浮酱推荐）
- docker-compose 内部网络 `lexisflow-net`
- 只暴露 app 的 8080 端口到宿主机 `127.0.0.1:8080`（仅本机访问，反向代理留给后续）
- mysql/redis 不暴露端口，仅内部网络可达（安全）
- 后续加 nginx/caddy 时再暴露 80/443

### D7. 数据持久化（浮浮酱推荐）
- mysql 数据：named volume `mysql-data`
- redis 数据：named volume `redis-data`（开启 RDB 持久化，AOF 关闭省内存）
- app 无状态，无 volume
- migrations 通过 bind mount（`./backend/migrations:/migrations:ro`）

### D8. 部署脚本（浮浮酱推荐）
`deploy/deploy.sh` 做这些事：
1. 检查 Docker + docker compose 已安装
2. 提示主人配置 `daemon.json`（如未配置）
3. 提示主人复制 `.env.example` 为 `.env` 并填写
4. `docker compose build`（构建 app 镜像）
5. `docker compose up migrate`（执行数据库迁移）
6. `docker compose up -d app mysql redis`（启动服务）
7. 等待 app healthcheck 通过
8. 输出部署状态

## ADDED Requirements

### Requirement: Docker 化构建
系统 SHALL 通过多阶段 Dockerfile 构建 Go 应用镜像，最终镜像基于 alpine 且体积 <30MB。

#### Scenario: 服务器构建镜像
- **WHEN** 在服务器上执行 `docker compose build`
- **THEN** Dockerfile 用 golang:1.26-alpine 阶段编译 backend/cmd/lexisflow
- **AND** 最终镜像基于 alpine:latest + ca-certificates + 二进制
- **AND** 镜像体积 <30MB

#### Scenario: Go module 代理
- **WHEN** builder 阶段执行 `go mod download`
- **THEN** 通过 GOPROXY=https://goproxy.cn,direct 拉取依赖
- **AND** 即使无 VPN 也能成功

### Requirement: Docker Compose 编排
系统 SHALL 通过 docker-compose.yml 编排 app + mysql + redis + migrate 四个服务，含依赖关系、健康检查、资源限制。

#### Scenario: 服务依赖
- **WHEN** 执行 `docker compose up -d`
- **THEN** mysql 与 redis 先启动
- **AND** app 等待 mysql 与 redis healthcheck 通过后才启动

#### Scenario: 资源限制
- **WHEN** 任意服务尝试超出 mem_limit
- **THEN** 容器被 OOM killer 限制
- **AND** 其他服务不受影响

#### Scenario: 一键启停
- **WHEN** 执行 `docker compose up -d` / `docker compose down`
- **THEN** 所有服务按依赖顺序启动/停止
- **AND** 数据卷保留（除非显式 `-v`）

### Requirement: 国内镜像源
系统 SHALL 配置阿里云 registry mirror，保证国内 VPS 无需 VPN 即可拉取镜像。

#### Scenario: 镜像拉取
- **WHEN** docker pull mysql:8.0
- **THEN** 通过阿里云 mirror 拉取
- **AND** 速度 ≥1MB/s（视主人网络）

### Requirement: 数据库迁移容器化
系统 SHALL 通过一次性 migrate 容器执行数据库迁移，不依赖宿主机安装 migrate CLI。

#### Scenario: 执行迁移
- **WHEN** 执行 `docker compose up migrate`
- **THEN** migrate 容器启动，连接 mysql，应用 migrations/ 下所有 up 文件
- **AND** 执行完毕容器退出，restart policy 为 no

### Requirement: 配置管理
系统 SHALL 通过 .env 文件管理敏感配置，.env 不入版本控制。

#### Scenario: 首次部署
- **WHEN** 主人首次部署
- **THEN** 复制 .env.example 为 .env，填写密码等敏感字段
- **AND** docker compose 通过 env_file 读取并注入到容器

#### Scenario: .env 不入版本控制
- **WHEN** git status
- **THEN** .env 文件不出现在变更列表

### Requirement: 一键部署脚本
系统 SHALL 提供 deploy.sh 脚本，完成从代码拉取到服务启动的全流程。

#### Scenario: 首次部署
- **WHEN** 主人在服务器上执行 `bash deploy/deploy.sh`
- **THEN** 脚本检查环境、提示配置、构建镜像、执行迁移、启动服务
- **AND** 输出部署状态与后续操作建议

#### Scenario: 更新部署
- **WHEN** 主人 git pull 后再次执行 deploy.sh
- **THEN** 脚本重新构建镜像、执行迁移、滚动重启 app
- **AND** 数据卷不丢失

### Requirement: 数据持久化
系统 SHALL 通过 named volume 持久化 mysql 与 redis 数据。

#### Scenario: 容器删除重建
- **WHEN** 执行 `docker compose down && docker compose up -d`（不带 -v）
- **THEN** mysql 与 redis 数据完整保留
- **AND** app 重新连接后数据可见
