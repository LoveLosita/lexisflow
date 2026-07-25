# Tasks

> change-id: `docker-deploy`
> 实现顺序：Dockerfile → compose 文件 → 配置文件 → 部署脚本 → 文档 → 验证

## 阶段 1：Docker 化构建

- [x] Task 1: 编写 Dockerfile（多阶段构建）
  - [x] SubTask 1.1: 在项目根目录创建 `Dockerfile`
  - [x] SubTask 1.2: Stage 1 (builder)：`FROM golang:1.26-alpine AS builder`，设置 `GOPROXY=https://goproxy.cn,direct`、`CGO_ENABLED=0`，`WORKDIR /build`，复制 `backend/go.mod` + `backend/go.sum`，`go mod download`，复制 `backend/` 源码，`go build -o lexisflow ./cmd/lexisflow`
  - [x] SubTask 1.3: Stage 2 (runtime)：`FROM alpine:latest`，`RUN apk add --no-cache ca-certificates tzdata`，`WORKDIR /app`，`COPY --from=builder /build/lexisflow .`，`ENTRYPOINT ["./lexisflow"]`
  - [x] SubTask 1.4: 创建 `.dockerignore`，排除 `frontend/`、`backend/bin/`、`backend/migrations/`（migrations 单独 bind mount）、`.git/`、`*.md`、`.trae/`、`implementation-notes/`
  - [ ] 验证：本地 `docker build -t lexisflow:test .` 成功，镜像体积 <30MB（本机 Docker 不可用，待目标 VPS 验证；已人工核对 Dockerfile 关键点）

## 阶段 2：Docker Compose 编排

- [x] Task 2: 编写 docker-compose.yml
  - [x] SubTask 2.1: 定义 4 个服务：app、mysql、redis、migrate
  - [x] SubTask 2.2: app 服务：build context 为根目录，ports `127.0.0.1:8080:8080`，env_file `.env`，depends_on mysql+redis (service_healthy)，mem_limit 256m，healthcheck 用 curl /api/health
  - [x] SubTask 2.3: mysql 服务：image `mysql:8.0`，env_file `.env`（读 MYSQL_PASSWORD/MYSQL_DATABASE 等），volumes `mysql-data:/var/lib/mysql` + `./docker/mysql/my.cnf:/etc/mysql/conf.d/my.cnf:ro`，mem_limit 512m，healthcheck `mysqladmin ping`，不暴露端口
  - [x] SubTask 2.4: redis 服务：image `redis:7-alpine`，volumes `redis-data:/data` + `./docker/redis/redis.conf:/usr/local/etc/redis/redis.conf:ro`，command `redis-server /usr/local/etc/redis/redis.conf`，mem_limit 128m，healthcheck `redis-cli ping`，不暴露端口
  - [x] SubTask 2.5: migrate 服务：image `migrate/migrate`，depends_on mysql (service_healthy)，volumes `./backend/migrations:/migrations:ro`，command 拼接 DSN，restart "no"，mem_limit 128m
  - [x] SubTask 2.6: 定义 named volumes `mysql-data`、`redis-data`
  - [x] SubTask 2.7: 定义内部网络 `lexisflow-net`，所有服务加入
  - [ ] 验证：`docker compose config` 解析无错（本机 Docker 不可用，待目标 VPS 验证；已人工核对 compose 文件结构）

## 阶段 3：配置文件

- [x] Task 3: 编写 MySQL 与 Redis 的内存优化配置
  - [x] SubTask 3.1: `docker/mysql/my.cnf`：`[mysqld]` 段，`innodb_buffer_pool_size=128M`、`max_connections=50`、`performance_schema=OFF`、`innodb_log_file_size=32M`、`tmp_table_size=32M`、`max_heap_table_size=32M`、`character-set-server=utf8mb4`、`collation-server=utf8mb4_unicode_ci`
  - [x] SubTask 3.2: `docker/redis/redis.conf`：`maxmemory 64mb`、`maxmemory-policy allkeys-lru`、`save 900 1`（RDB，省内存）、`appendonly no`（关闭 AOF）、`tcp-keepalive 300`
  - [x] 验证：配置文件语法正确（人工核对，关键字段全部就位）

- [x] Task 4: 编写 .env.example 与 .gitignore 更新
  - [x] SubTask 4.1: `.env.example` 列出所有变量：
    ```
    # MySQL
    MYSQL_ROOT_PASSWORD=changeme-root
    MYSQL_DATABASE=lexisflow
    MYSQL_USER=lexisflow
    MYSQL_PASSWORD=changeme
    
    # Redis（本阶段无密码，留空）
    
    # Go 应用配置（viper 环境变量，前缀 LEXISFLOW_）
    LEXISFLOW_APP_ENVIRONMENT=production
    LEXISFLOW_MYSQL_HOST=mysql
    LEXISFLOW_MYSQL_PORT=3306
    LEXISFLOW_MYSQL_USER=lexisflow
    LEXISFLOW_MYSQL_PASSWORD=changeme
    LEXISFLOW_MYSQL_DATABASE=lexisflow
    LEXISFLOW_REDIS_HOST=redis
    LEXISFLOW_REDIS_PORT=6379
    LEXISFLOW_JWT_SECRET=changeme-at-least-32-chars
    LEXISFLOW_JWT_TTL=24h
    LEXISFLOW_CACHE_TTL=1h
    LEXISFLOW_ADMIN_USERNAME=admin
    LEXISFLOW_ADMIN_PASSWORD=changeme-admin
    ```
  - [x] SubTask 4.2: `.gitignore` 增加 `.env` 条目（已存在，未重复追加）
  - [x] 验证：`.env` 不出现在 git status（git check-ignore .env 命中）

## 阶段 4：部署脚本与文档

- [x] Task 5: 编写 daemon.json 示例
  - [x] SubTask 5.1: `deploy/daemon.json.example`：配置阿里云 registry mirror（占位地址，主人在阿里云控制台获取个人加速器地址后替换）
    ```json
    {
      "registry-mirrors": ["https://your-personal-id.mirror.aliyuncs.com"]
    }
    ```
  - [x] 验证：JSON 语法正确

- [x] Task 6: 编写 deploy.sh 部署脚本
  - [x] SubTask 6.1: `deploy/deploy.sh`，bash 脚本，set -euo pipefail
  - [x] SubTask 6.2: 检查 docker 与 docker compose 已安装（command -v）
  - [x] SubTask 6.3: 检查 .env 文件存在，不存在则提示从 .env.example 复制并退出
  - [x] SubTask 6.4: 检查 daemon.json 是否配置 registry-mirrors，未配置则提示参考 daemon.json.example
  - [x] SubTask 6.5: `docker compose build`（构建 app 镜像）
  - [x] SubTask 6.6: `docker compose up -d mysql redis`，等待 healthy
  - [x] SubTask 6.7: `docker compose up migrate`（执行迁移，一次性）
  - [x] SubTask 6.8: `docker compose up -d app`
  - [x] SubTask 6.9: 等待 app healthcheck 通过（最多 30s）
  - [x] SubTask 6.10: 输出部署状态（docker compose ps）与 curl /api/health 的结果
  - [x] 验证：`bash -n deploy/deploy.sh` 语法检查通过

- [x] Task 7: 编写部署文档
  - [x] SubTask 7.1: `deploy/README.md`，包含：
    - 前置要求（Docker、docker compose、阿里云加速器地址）
    - 首次部署步骤（配 daemon.json、克隆仓库、复制 .env、运行 deploy.sh）
    - 更新部署步骤（git pull、运行 deploy.sh）
    - 常用运维命令（docker compose logs/ps/restart/down）
    - 资源占用说明（内存预算表）
    - 故障排查（镜像拉取失败、健康检查不通过、OOM 等）
  - [x] 验证：文档可读性自查

## 阶段 5：本地验证

- [~] Task 8: 本地构建验证（本机 Docker 不可用，已人工核对全部文件；实际 build 待目标 VPS）
  - [ ] SubTask 8.1: `docker build -t lexisflow:test .` 成功（待目标 VPS）
  - [ ] SubTask 8.2: `docker image ls lexisflow:test` 体积 <30MB（待目标 VPS）
  - [ ] SubTask 8.3: `docker compose config` 解析无错（待目标 VPS）
  - [~] 验证：本机 Docker daemon 不可用，已人工核对 Dockerfile / compose / 配置 / 脚本 / 文档全部关键点；实际 build 与 compose config 待目标 VPS 执行

- [~] Task 9: 端到端部署验证（需 Docker daemon 运行）
  - [ ] SubTask 9.1: 复制 .env.example 为 .env，修改密码（待目标 VPS）
  - [ ] SubTask 9.2: `bash deploy/deploy.sh` 完整执行（待目标 VPS）
  - [ ] SubTask 9.3: `curl http://127.0.0.1:8080/api/health` 返回 `{"status":"ok","db":"ok","redis":"ok"}`（待目标 VPS）
  - [ ] SubTask 9.4: POST /api/auth/login 获取 token（待目标 VPS）
  - [ ] SubTask 9.5: 用 token 创建草稿、发布、查询公开列表与详情（待目标 VPS）
  - [ ] SubTask 9.6: `docker compose down`（不带 -v）后再次 up，数据保留（待目标 VPS）
  - [~] 验证：本机无 Docker daemon + 无目标 VPS 访问，跳过；待主人在目标 VPS 上执行 deploy.sh 后逐项验证

## 阶段 6：收尾

- [x] Task 10: 更新决策日志与 grep 检查
  - [x] SubTask 10.1: 追加决策到 `implementation-notes/2026-07-25.md`（阶段 1-4 决策已在 11:25-11:30 追加，阶段 5-6 无新增替主人拍板的决策）
  - [x] SubTask 10.2: grep 检查全仓库无 Trae 字样（排除 .trae/；.dockerignore 中的 `.trae/` 为必要排除项）
  - [x] 验证：决策日志完整；无 Trae 字样污染

# Task Dependencies

- Task 1 → Task 2（compose 引用 Dockerfile）
- Task 2 → Task 3（compose 引用 mysql/redis 配置文件）
- Task 2 → Task 4（compose 依赖 .env）
- Task 1-7 → Task 8（本地验证依赖所有文件就绪）
- Task 8 → Task 9（端到端依赖本地构建通过）
- Task 9 → Task 10（收尾在验证后）

# 可并行任务

- Task 3（mysql/redis 配置）与 Task 4（.env）与 Task 5（daemon.json）可并行
- Task 6（deploy.sh）与 Task 7（README）可并行（依赖 Task 1-5 完成）
