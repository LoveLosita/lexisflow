#!/usr/bin/env bash
# deploy.sh —— lexisflow 一键部署脚本
# 功能：环境检查 → 构建镜像 → 启动依赖 → 执行迁移 → 启动 app → 输出状态
# 用法：在仓库根目录执行 `bash deploy/deploy.sh`

set -euo pipefail

# ------------------------------------------------------------
# 切换到仓库根目录（deploy.sh 所在目录的上一级）
# ------------------------------------------------------------
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$PROJECT_ROOT"

# ------------------------------------------------------------
# 彩色输出（非 TTY 时自动降级为无色，避免日志文件里出现转义字符）
# ------------------------------------------------------------
if [ -t 1 ]; then
  COLOR_GREEN='\033[0;32m'
  COLOR_YELLOW='\033[0;33m'
  COLOR_RED='\033[0;31m'
  COLOR_RESET='\033[0m'
else
  COLOR_GREEN=''
  COLOR_YELLOW=''
  COLOR_RED=''
  COLOR_RESET=''
fi

log_info()  { echo -e "${COLOR_GREEN}[INFO]${COLOR_RESET} $*"; }
log_warn()  { echo -e "${COLOR_YELLOW}[WARN]${COLOR_RESET} $*"; }
log_error() { echo -e "${COLOR_RED}[ERROR]${COLOR_RESET} $*" >&2; }
log_step()  { echo ""; echo -e "${COLOR_GREEN}=== $* ===${COLOR_RESET}"; }

# ------------------------------------------------------------
# 等待服务 healthcheck 通过
# 参数：$1=compose 服务名，$2=超时秒数
# 返回：0 健康；1 超时或无 healthcheck
# ------------------------------------------------------------
wait_for_healthy() {
  local service=$1
  local timeout=$2
  local elapsed=0
  local status=""

  log_info "等待 ${service} 健康检查通过（最多 ${timeout}s）..."
  while [ $elapsed -lt $timeout ]; do
    local cid
    cid=$(docker compose ps -q "$service" 2>/dev/null || echo "")
    if [ -z "$cid" ]; then
      sleep 2
      elapsed=$((elapsed + 2))
      continue
    fi
    status=$(docker inspect --format='{{if .State.Health}}{{.State.Health.Status}}{{else}}no-healthcheck{{end}}' "$cid" 2>/dev/null || echo "")
    case "$status" in
      healthy)
        log_info "${service} 已健康"
        return 0
        ;;
      no-healthcheck)
        log_error "${service} 容器无 healthcheck 配置，无法等待"
        return 1
        ;;
    esac
    sleep 2
    elapsed=$((elapsed + 2))
  done
  log_error "${service} 在 ${timeout}s 内未健康，最后状态：${status:-未知}"
  return 1
}

# ------------------------------------------------------------
# 步骤 0：环境检查
# ------------------------------------------------------------
log_step "环境检查"

if ! command -v docker >/dev/null 2>&1; then
  log_error "未安装 docker，请先安装 Docker"
  exit 1
fi
log_info "docker 已安装：$(docker --version)"

if ! docker compose version >/dev/null 2>&1; then
  log_error "未安装 docker compose plugin，请先安装 docker-compose-plugin"
  exit 1
fi
log_info "docker compose 已安装：$(docker compose version --short)"

if [ ! -f .env ]; then
  log_error "未找到 .env 文件"
  log_warn "请执行：cp .env.example .env"
  log_warn "然后编辑 .env 填写真实密码（所有 changeme 必须修改，LEXISFLOW_JWT_SECRET 至少 32 字符）"
  exit 1
fi
log_info ".env 文件已存在"

# 检查 daemon.json 是否配置 registry-mirrors
# 不退出：可能用其他方式配置了镜像源，或本身就在海外网络
DAEMON_JSON="/etc/docker/daemon.json"
if [ ! -f "$DAEMON_JSON" ] || ! grep -q "registry-mirrors" "$DAEMON_JSON" 2>/dev/null; then
  log_warn "/etc/docker/daemon.json 未配置 registry-mirrors"
  log_warn "国内 VPS 拉取 Docker Hub 镜像可能极慢或失败"
  log_warn "请参考 deploy/daemon.json.example 配置阿里云加速器"
  log_warn "（已用其他方式配置镜像源、或非国内网络，可忽略此提示）"
else
  log_info "daemon.json 已配置 registry-mirrors"
fi

# ------------------------------------------------------------
# 步骤 1：构建 app 镜像
# ------------------------------------------------------------
log_step "构建 app 镜像"
log_info "执行 docker compose build..."
docker compose build

# ------------------------------------------------------------
# 步骤 2：启动 mysql + redis，等待健康
# ------------------------------------------------------------
log_step "启动 mysql 与 redis"
log_info "执行 docker compose up -d mysql redis..."
docker compose up -d mysql redis

if ! wait_for_healthy mysql 60; then
  log_error "mysql 健康检查失败，请查看日志：docker compose logs mysql"
  exit 1
fi

if ! wait_for_healthy redis 60; then
  log_error "redis 健康检查失败，请查看日志：docker compose logs redis"
  exit 1
fi

# ------------------------------------------------------------
# 步骤 3：执行数据库迁移（一次性容器，会阻塞直到完成）
# ------------------------------------------------------------
log_step "执行数据库迁移"
log_info "执行 docker compose up migrate ..."
docker compose up migrate
log_info "迁移完成"

# ------------------------------------------------------------
# 步骤 4：启动 app 并等待 healthcheck
# ------------------------------------------------------------
log_step "启动 app"
log_info "执行 docker compose up -d app..."
docker compose up -d app

if ! wait_for_healthy app 30; then
  log_error "app 健康检查失败，请查看日志：docker compose logs app"
  exit 1
fi

# ------------------------------------------------------------
# 步骤 5：输出部署状态与健康检查接口
# ------------------------------------------------------------
log_step "部署状态"
docker compose ps

log_step "健康检查接口"
log_info "curl http://127.0.0.1:8081/api/health"
if curl -fsS http://127.0.0.1:8081/api/health; then
  echo ""
  log_info "应用健康检查接口返回正常"
else
  log_warn "健康检查接口访问失败（可能 app 仍在启动中，稍后再试）"
fi

# ------------------------------------------------------------
# 步骤 6：后续操作提示
# ------------------------------------------------------------
log_step "部署完成"
cat <<EOF
常用运维命令：
  查看服务状态：  docker compose ps
  查看 app 日志： docker compose logs -f app
  查看 mysql 日志：docker compose logs -f mysql
  查看 redis 日志：docker compose logs -f redis
  重启 app：      docker compose restart app
  停止所有服务：  docker compose down
  启动所有服务：  docker compose up -d

管理员登录：
  POST http://127.0.0.1:8081/api/auth/login
  Body: {"username":"<LEXISFLOW_ADMIN_USERNAME>","password":"<LEXISFLOW_ADMIN_PASSWORD>"}
  账号密码见 .env 中的 LEXISFLOW_ADMIN_USERNAME / LEXISFLOW_ADMIN_PASSWORD

更多内容请参考 deploy/README.md
EOF
