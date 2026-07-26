#!/usr/bin/env bash
# dev.sh —— lexisflow 本地开发一键启动脚本
#
# 功能：启动后端 Docker（mysql + redis + app）+ 前端 Vite dev server
# 用法：在仓库根目录执行 `bash dev.sh`
#
# 启动后：
#   - 后端 API：http://localhost:8081/api
#   - 前端页面：http://localhost:5173
#   - 前端 /api 请求自动 proxy 到后端
#
# 停止：Ctrl+C 会同时停掉前端 dev server 与后端 Docker 服务

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# 彩色输出
if [ -t 1 ]; then
  COLOR_GREEN='\033[0;32m'
  COLOR_YELLOW='\033[0;33m'
  COLOR_RED='\033[0;31m'
  COLOR_CYAN='\033[0;36m'
  COLOR_RESET='\033[0m'
else
  COLOR_GREEN=''
  COLOR_YELLOW=''
  COLOR_RED=''
  COLOR_CYAN=''
  COLOR_RESET=''
fi

log_info()  { echo -e "${COLOR_GREEN}[INFO]${COLOR_RESET} $*"; }
log_warn()  { echo -e "${COLOR_YELLOW}[WARN]${COLOR_RESET} $*"; }
log_error() { echo -e "${COLOR_RED}[ERROR]${COLOR_RESET} $*" >&2; }
log_step()  { echo ""; echo -e "${COLOR_CYAN}=== $* ===${COLOR_RESET}"; }

# 清理函数：Ctrl+C 时同时停掉前端与后端
cleanup() {
  log_step "停止服务"
  if [ -n "${FRONTEND_PID:-}" ] && kill -0 "$FRONTEND_PID" 2>/dev/null; then
    log_info "停止前端 dev server（PID $FRONTEND_PID）..."
    kill "$FRONTEND_PID" 2>/dev/null || true
    wait "$FRONTEND_PID" 2>/dev/null || true
  fi
  log_info "停止后端 Docker 服务..."
  docker compose down 2>/dev/null || true
  log_info "已停止所有服务"
}
trap cleanup EXIT INT TERM

# ------------------------------------------------------------
# 步骤 0：环境检查
# ------------------------------------------------------------
log_step "环境检查"

if ! command -v docker >/dev/null 2>&1; then
  log_error "未安装 docker，请先安装 Docker"
  exit 1
fi

if ! command -v npm >/dev/null 2>&1; then
  log_error "未安装 npm，请先安装 Node.js"
  exit 1
fi

if [ ! -f .env ]; then
  log_error "未找到 .env 文件"
  log_warn "请执行：cp .env.example .env  然后按需修改"
  exit 1
fi

log_info "docker: $(docker --version)"
log_info "npm: $(npm --version)"

# ------------------------------------------------------------
# 步骤 1：启动后端 Docker 服务（mysql + redis + 迁移 + app）
# ------------------------------------------------------------
log_step "启动后端 Docker 服务"

# 若 app 容器已在跑，先跳过构建；否则走完整 deploy 流程
APP_RUNNING=$(docker compose ps -q app 2>/dev/null || echo "")
if [ -n "$APP_RUNNING" ] && docker inspect --format='{{.State.Running}}' "$APP_RUNNING" 2>/dev/null | grep -q true; then
  log_info "后端 app 容器已在运行，跳过启动"
else
  log_info "构建镜像..."
  docker compose build app migrate

  log_info "启动 mysql + redis..."
  docker compose up -d mysql redis

  log_info "等待 mysql 健康..."
  for i in $(seq 1 60); do
    CID=$(docker compose ps -q mysql 2>/dev/null || echo "")
    if [ -n "$CID" ]; then
      STATUS=$(docker inspect --format='{{if .State.Health}}{{.State.Health.Status}}{{else}}no-healthcheck{{end}}' "$CID" 2>/dev/null || echo "")
      if [ "$STATUS" = "healthy" ]; then
        log_info "mysql 已健康"
        break
      fi
    fi
    sleep 2
    [ $i -eq 60 ] && { log_error "mysql 健康检查超时"; exit 1; }
  done

  log_info "执行数据库迁移..."
  docker compose up migrate

  log_info "启动 app..."
  docker compose up -d app

  log_info "等待 app 健康..."
  for i in $(seq 1 30); do
    CID=$(docker compose ps -q app 2>/dev/null || echo "")
    if [ -n "$CID" ]; then
      STATUS=$(docker inspect --format='{{if .State.Health}}{{.State.Health.Status}}{{else}}no-healthcheck{{end}}' "$CID" 2>/dev/null || echo "")
      if [ "$STATUS" = "healthy" ]; then
        log_info "app 已健康"
        break
      fi
    fi
    sleep 2
    [ $i -eq 30 ] && { log_warn "app 健康检查超时，继续启动前端（可能仍在初始化）"; }
  done
fi

# 验证后端
log_info "验证后端 API..."
if curl -fsS http://127.0.0.1:8081/api/health >/dev/null 2>&1; then
  log_info "后端 API 健康检查通过 ✓"
else
  log_warn "后端 API 暂未就绪，仍继续启动前端"
fi

# ------------------------------------------------------------
# 步骤 2：安装前端依赖（若 node_modules 不存在）
# ------------------------------------------------------------
log_step "准备前端"
if [ ! -d frontend/node_modules ]; then
  log_info "首次运行，安装前端依赖..."
  (cd frontend && npm install)
else
  log_info "前端依赖已安装，跳过"
fi

# ------------------------------------------------------------
# 步骤 3：启动前端 dev server（前台运行，Ctrl+C 退出）
# ------------------------------------------------------------
log_step "启动前端 dev server"
log_info "前端访问地址：http://localhost:5173"
log_info "后端 API 地址：http://localhost:8081/api"
log_info "按 Ctrl+C 停止所有服务"
echo ""

cd frontend
npm run dev &
FRONTEND_PID=$!

# 等待前端进程退出（Ctrl+C 触发 trap cleanup）
wait "$FRONTEND_PID"
