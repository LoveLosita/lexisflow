# lexisflow 部署文档

本文档面向 Docker 化一键部署场景。服务器只需拿到代码仓库并配好镜像源，即可通过 `deploy/deploy.sh` 完成全流程部署。

---

## 一、前置要求

| 项 | 说明 |
|----|------|
| 操作系统 | Linux（已在 Ubuntu / Debian 系上验证思路，CentOS 同样可用） |
| 内存 | 建议 ≥ 2GB（当前内存预算合计约 1GB，剩余留给系统；2GB 机器绰绰有余） |
| Docker | 已安装，且 `docker --version` 可正常输出 |
| docker compose plugin | 已安装（v2 插件形态，命令为 `docker compose`，非旧版 `docker-compose`） |
| 阿里云加速器地址 | 在 [阿里云容器镜像服务控制台](https://cr.console.aliyun.com/) 获取个人专属加速器地址，形如 `https://<your-id>.mirror.aliyuncs.com` |

### 如何获取阿里云个人加速器地址

1. 登录 [阿里云容器镜像服务控制台](https://cr.console.aliyun.com/)
2. 左侧菜单：**容器镜像服务** → **镜像工具** → **镜像加速器**
3. 页面会显示专属加速器地址（每个阿里云账号一个），复制备用
4. 该地址在后续步骤中替换 `deploy/daemon.json.example` 里的占位地址

---

## 二、首次部署步骤

### 步骤 1：配置 Docker 镜像源

将示例配置复制为 Docker daemon 配置，并替换为你的阿里云加速器地址：

```bash
# 复制示例文件到 Docker daemon 配置位置
sudo cp deploy/daemon.json.example /etc/docker/daemon.json

# 编辑文件，把 your-personal-id 替换为你的阿里云账号 ID
sudo vi /etc/docker/daemon.json
```

替换后的文件内容应类似：

```json
{
  "registry-mirrors": ["https://12345678.mirror.aliyuncs.com"]
}
```

重启 Docker 让配置生效：

```bash
sudo systemctl restart docker
```

验证镜像源生效：

```bash
docker info | grep -A 2 "Registry Mirrors"
```

### 步骤 2：克隆代码仓库

```bash
# 替换为你的仓库地址
git clone <your-repo-url> lexisflow
cd lexisflow
```

### 步骤 3：复制 .env.example 为 .env 并填写

```bash
cp .env.example .env
vi .env
```

**重点提示（务必逐项检查）：**

| 字段 | 要求 |
|------|------|
| `MYSQL_ROOT_PASSWORD` | 必须改，不能用 `changeme-root` |
| `MYSQL_PASSWORD` | 必须改，且与 `LEXISFLOW_MYSQL_PASSWORD` 保持一致 |
| `LEXISFLOW_MYSQL_PASSWORD` | 必须改，且与 `MYSQL_PASSWORD` 保持一致 |
| `LEXISFLOW_JWT_SECRET` | **至少 32 字符**，建议用 `openssl rand -base64 48` 生成随机串 |
| `LEXISFLOW_ADMIN_USERNAME` | 建议改默认值 `admin` |
| `LEXISFLOW_ADMIN_PASSWORD` | 必须改，至少 8 字符 |

> 所有 `changeme` 占位符都必须替换。`MYSQL_PASSWORD` 与 `LEXISFLOW_MYSQL_PASSWORD` 必须一致（前者用于 MySQL 初始化用户，后者用于 app 连接）。

### 步骤 4：运行部署脚本

```bash
bash deploy/deploy.sh
```

脚本会自动完成：

1. 检查 docker / docker compose 已安装
2. 检查 `.env` 已就绪
3. 提示 daemon.json 镜像源是否配置（仅提示，不强制）
4. `docker compose build` 构建 app 镜像
5. 启动 mysql + redis，等待 healthcheck 通过（最多 60s 各）
6. `docker compose up migrate` 执行数据库迁移（一次性容器）
7. 启动 app，等待 healthcheck 通过（最多 30s）
8. 输出 `docker compose ps` 状态与 `curl /api/health` 结果
9. 输出后续运维命令提示

正常完成后，应用监听在 `127.0.0.1:8080`。

---

## 三、更新部署步骤

代码更新后只需 `git pull` 再跑一次脚本：

```bash
git pull
bash deploy/deploy.sh
```

`deploy.sh` 会自动：

- 重新构建 app 镜像（layer cache 命中时仅几秒）
- 启动 mysql/redis（已在运行则无操作）
- 执行 migrate（已应用的迁移会跳过，幂等）
- 重建并启动 app 容器

**数据卷不会丢失**——mysql-data 与 redis-data 是 named volume，`docker compose down`（不带 `-v`）不会删除它们。

---

## 四、常用运维命令

| 命令 | 作用 |
|------|------|
| `docker compose ps` | 查看所有服务状态 |
| `docker compose logs -f app` | 实时查看 app 日志（Ctrl+C 退出） |
| `docker compose logs -f mysql` | 实时查看 mysql 日志 |
| `docker compose logs -f redis` | 实时查看 redis 日志 |
| `docker compose restart app` | 重启 app（其他服务不动） |
| `docker compose down` | 停止所有服务，**数据卷保留** |
| `docker compose down -v` | 停止并**删除数据卷**（危险！数据全丢） |
| `docker compose up -d` | 启动所有服务（已启动的无操作） |
| `docker compose up -d --build app` | 强制重建并启动 app |
| `docker stats` | 查看各容器实时资源占用 |

---

## 五、资源占用说明

各服务的内存预算（在 `docker-compose.yml` 的 `mem_limit` 中配置）：

| 服务 | mem_limit | 配置要点 |
|------|-----------|---------|
| mysql | 512MB | `innodb_buffer_pool_size=128M`、`max_connections=50`、`performance_schema=OFF` |
| redis | 128MB | `maxmemory 64mb`、`maxmemory-policy allkeys-lru`、关闭 AOF |
| app | 256MB | Go runtime 默认 `GOGC=100` |
| migrate | 128MB | 一次性容器，执行完即退出释放 |
| **合计上限** | **1024MB** | **系统预留约 900MB** |

系统预留约 900MB 给内核 + Docker daemon + page cache，2GB 机器绰绰有余；内存更宽裕的机器可适当调高 `innodb_buffer_pool_size` 与 `maxmemory`。

查看实时占用：

```bash
docker stats --no-stream
```

---

## 六、故障排查

### 1. 镜像拉取失败 / 速度极慢

**现象**：`docker compose up` 阶段卡在拉取 `mysql:8.0`、`redis:7-alpine`、`migrate/migrate` 等镜像，超时或报错。

**排查**：

```bash
# 检查镜像源是否配置
docker info | grep -A 2 "Registry Mirrors"

# 检查 daemon.json
cat /etc/docker/daemon.json
```

**处理**：

- 确认 `/etc/docker/daemon.json` 存在且含 `registry-mirrors`
- 确认加速器地址有效（去阿里云控制台核对）
- `sudo systemctl restart docker` 让配置生效
- 仍失败可能是阿里云加速器临时不可用，可换用其他公共镜像源

### 2. 健康检查不通过

**现象**：deploy.sh 报 `mysql 在 60s 内未健康` 或 `app 在 30s 内未健康`。

**排查**：

```bash
# 看对应服务日志
docker compose logs mysql
docker compose logs redis
docker compose logs app

# 看容器状态（含 healthcheck 失败计数）
docker compose ps
docker inspect --format='{{json .State.Health}}' $(docker compose ps -q app) | jq
```

**常见原因**：

- mysql：`MYSQL_PASSWORD` 与 `LEXISFLOW_MYSQL_PASSWORD` 不一致，app 连不上
- app：迁移未完成就启动，或 `LEXISFLOW_JWT_SECRET` 未填导致启动失败
- redis：`maxmemory` 设太小被 OOM

### 3. OOM killed

**现象**：容器被 kill，`docker compose ps` 显示 `Exited (137)`，或日志里出现 `OOMKilled`。

**排查**：

```bash
docker stats --no-stream
docker compose logs <service>
```

**处理**：

- 调整 `docker-compose.yml` 里对应服务的 `mem_limit`
- 优化服务自身配置（如 mysql 的 `innodb_buffer_pool_size`、redis 的 `maxmemory`）
- 内存已无余量时考虑升级内存或换用更轻的镜像

### 4. 端口冲突

**现象**：`docker compose up` 报 `bind: address already in use` 涉及 `8080`。

**排查**：

```bash
sudo lsof -i :8080
# 或
sudo ss -tlnp | grep :8080
```

**处理**：

- 停掉占用 8080 的进程
- 或修改 `docker-compose.yml` 里 app 的端口映射（如 `127.0.0.1:8081:8080`），同时改 `deploy.sh` 里的 curl 地址

### 5. 数据丢失

**现象**：重启后数据库空了，管理员账户消失。

**排查**：

```bash
# 查看数据卷
docker volume ls | grep lexisflow
docker volume inspect lexisflow_mysql-data
```

**预防**：

- 永远不要用 `docker compose down -v`，除非确实要清空数据
- 用 `docker compose down` 或 `docker compose stop` 都是安全的
- 若误删数据卷，只能从备份恢复（备份脚本留给后续运维阶段）
