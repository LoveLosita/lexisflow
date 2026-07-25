# Checklist

> change-id: `docker-deploy`
> 验收检查清单，每完成一项打勾。

## Dockerfile

- [x] Dockerfile 存在于项目根目录
- [x] 多阶段构建（builder + runtime）
- [x] builder 阶段用 golang:1.26-alpine
- [x] builder 阶段设置 GOPROXY=https://goproxy.cn,direct
- [x] builder 阶段设置 CGO_ENABLED=0
- [x] builder 阶段先复制 go.mod/go.sum 再 go mod download（利用层缓存）
- [x] runtime 阶段用 alpine:latest
- [x] runtime 阶段安装 ca-certificates 和 tzdata
- [x] runtime 阶段只复制二进制（无源码、无 .git）
- [x] ENTRYPOINT 为 ["./lexisflow"]
- [x] .dockerignore 排除 frontend/、backend/bin/、backend/migrations/、.git/、*.md、.trae/、implementation-notes/
- [ ] 本地 docker build 成功（本机 Docker 不可用，待目标 VPS 验证）
- [ ] 镜像体积 <30MB（本机 Docker 不可用，待目标 VPS 验证）

## docker-compose.yml

- [x] 定义 4 个服务：app、mysql、redis、migrate
- [x] app 服务 build context 为根目录
- [x] app 端口映射 127.0.0.1:8080:8080（仅本机访问）
- [x] app env_file 引用 .env
- [x] app depends_on mysql + redis (service_healthy)
- [x] app mem_limit 256m
- [x] app healthcheck 调用 /api/health（用 wget --spider，alpine 无 curl）
- [x] mysql image mysql:8.0
- [x] mysql env 读取 MYSQL_ROOT_PASSWORD/MYSQL_DATABASE/MYSQL_USER/MYSQL_PASSWORD
- [x] mysql volume mysql-data:/var/lib/mysql
- [x] mysql volume ./docker/mysql/my.cnf 挂载到 /etc/mysql/conf.d/my.cnf:ro
- [x] mysql mem_limit 512m
- [x] mysql healthcheck mysqladmin ping
- [x] mysql 不暴露端口
- [x] redis image redis:7-alpine
- [x] redis volume redis-data:/data
- [x] redis volume ./docker/redis/redis.conf 挂载
- [x] redis command redis-server /usr/local/etc/redis/redis.conf
- [x] redis mem_limit 128m
- [x] redis healthcheck redis-cli ping
- [x] redis 不暴露端口
- [x] migrate image migrate/migrate
- [x] migrate depends_on mysql (service_healthy)
- [x] migrate volume ./backend/migrations:/migrations:ro
- [x] migrate command -path /migrations -database <DSN> up
- [x] migrate restart "no"
- [x] migrate mem_limit 128m
- [x] named volumes: mysql-data、redis-data
- [x] 内部网络 lexisflow-net，所有服务加入
- [ ] docker compose config 解析无错（本机 Docker 不可用，待目标 VPS 验证）

## 配置文件

- [x] docker/mysql/my.cnf 存在
- [x] my.cnf 配置 innodb_buffer_pool_size=128M
- [x] my.cnf 配置 max_connections=50
- [x] my.cnf 配置 performance_schema=OFF
- [x] my.cnf 配置 innodb_log_file_size=32M
- [x] my.cnf 配置 character-set-server=utf8mb4
- [x] my.cnf 配置 collation-server=utf8mb4_unicode_ci
- [x] docker/redis/redis.conf 存在
- [x] redis.conf 配置 maxmemory 64mb
- [x] redis.conf 配置 maxmemory-policy allkeys-lru
- [x] redis.conf 配置 appendonly no
- [x] redis.conf 配置 save 900 1（RDB）
- [x] .env.example 存在且包含所有必需变量
- [x] .env.example 含 MYSQL_* 变量
- [x] .env.example 含 LEXISFLOW_* 变量（前缀正确）
- [x] .env.example 所有密码字段用 changeme 占位
- [x] .gitignore 含 .env 条目（已存在，未重复追加）

## 部署脚本

- [x] deploy/deploy.sh 存在
- [x] deploy.sh set -euo pipefail
- [x] deploy.sh 检查 docker 已安装
- [x] deploy.sh 检查 docker compose 已安装
- [x] deploy.sh 检查 .env 存在，不存在则提示并退出
- [x] deploy.sh 检查 daemon.json 是否配置 registry-mirrors
- [x] deploy.sh 执行 docker compose build
- [x] deploy.sh 启动 mysql + redis 并等待 healthy
- [x] deploy.sh 执行 docker compose up migrate
- [x] deploy.sh 启动 app 并等待 healthcheck
- [x] deploy.sh 输出部署状态与 curl /api/health 结果
- [x] bash -n deploy/deploy.sh 语法检查通过

## daemon.json 示例

- [x] deploy/daemon.json.example 存在
- [x] JSON 语法正确
- [x] 含 registry-mirrors 字段
- [x] 用占位地址，注释说明在阿里云控制台获取个人加速器地址

## 文档

- [x] deploy/README.md 存在
- [x] 含前置要求（Docker、docker compose、阿里云加速器）
- [x] 含首次部署步骤
- [x] 含更新部署步骤
- [x] 含常用运维命令
- [x] 含资源占用说明（内存预算表）
- [x] 含故障排查章节（含数据丢失预防）

## 本地验证

- [ ] docker build -t lexisflow:test . 成功（本机 Docker 不可用，待目标 VPS 验证）
- [ ] 镜像体积 <30MB（本机 Docker 不可用，待目标 VPS 验证）
- [ ] docker compose config 解析无错（本机 Docker 不可用，待目标 VPS 验证）
- [x] .env 不出现在 git status（git check-ignore .env 命中，未被追踪）

## 端到端验证（需 Docker daemon 运行）

> 以下项待主人在目标 VPS 上执行 deploy.sh 后验证。

- [ ] .env 已填写真实密码（待目标 VPS 验证）
- [ ] bash deploy/deploy.sh 完整执行（待目标 VPS 验证）
- [ ] curl http://127.0.0.1:8080/api/health 返回 ok（待目标 VPS 验证）
- [ ] POST /api/auth/login 获取 token 成功（待目标 VPS 验证）
- [ ] 用 token 创建草稿返回 201（待目标 VPS 验证）
- [ ] 用 token 发布文章返回 200（待目标 VPS 验证）
- [ ] GET /api/posts 公开列表返回已发布文章（待目标 VPS 验证）
- [ ] GET /api/posts/:slug 公开详情返回内容（待目标 VPS 验证）
- [ ] docker compose down（不带 -v）后 up，数据保留（待目标 VPS 验证）

## 规范与文档

- [x] implementation-notes/2026-07-25.md 追加本阶段决策
- [x] grep 检查全仓库无 Trae 字样（排除 .trae/；.dockerignore 中的 `.trae/` 为必要排除项，非字样污染）
- [x] AGENTS.md 已遵守
- [x] backend/ 业务代码零改动
