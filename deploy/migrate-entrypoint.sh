#!/bin/sh
# migrate-entrypoint.sh
# 按顺序执行 /migrations/*.up.sql 文件
#
# 参数（由 docker-compose command 传入）：
#   $1 = MySQL host
#   $2 = MySQL port
#   $3 = MySQL user
#   $4 = MySQL password
#   $5 = MySQL database
#
# 退出码：
#   0 = 全部 .up.sql 执行成功
#   非 0 = 连接失败或某个 .sql 执行失败

set -eu

HOST="${1:-}"
PORT="${2:-3306}"
USER="${3:-}"
PASSWORD="${4:-}"
DATABASE="${5:-}"

if [ -z "$HOST" ] || [ -z "$USER" ] || [ -z "$PASSWORD" ] || [ -z "$DATABASE" ]; then
    echo "错误：参数不完整。用法：$0 <host> <port> <user> <password> <database>" >&2
    exit 1
fi

if [ ! -d /migrations ]; then
    echo "错误：/migrations 目录不存在，请检查 bind mount" >&2
    exit 1
fi

# 等待 MySQL 可连接（最多 60s）
# --skip-ssl：MySQL 8.0 默认启用 SSL，容器间内网通信无需 SSL，
#   且自签证书会导致 mysql-client 报 "TLS/SSL error: self-signed certificate"。
#   注意：alpine 的 mysql-client 实为 mariadb-client，用 --skip-ssl 而非 --ssl-mode=DISABLED。
echo "等待 MySQL $HOST:$PORT 可连接..."
i=0
while [ $i -lt 30 ]; do
    if mysqladmin ping -h "$HOST" -P "$PORT" -u "$USER" -p"$PASSWORD" --skip-ssl --silent 2>/dev/null; then
        echo "MySQL 已就绪"
        break
    fi
    echo "  [$i] MySQL 未就绪，2s 后重试..."
    sleep 2
    i=$((i + 1))
done

if [ $i -ge 30 ]; then
    echo "错误：等待 MySQL 超时（60s）" >&2
    exit 1
fi

# 按文件名顺序执行所有 .up.sql
echo "开始执行 migrations..."
cd /migrations
for sql_file in *.up.sql; do
    if [ ! -f "$sql_file" ]; then
        echo "没有 .up.sql 文件，跳过"
        break
    fi
    echo "执行: $sql_file"
    if ! mysql -h "$HOST" -P "$PORT" -u "$USER" -p"$PASSWORD" --skip-ssl "$DATABASE" < "$sql_file"; then
        echo "错误：执行 $sql_file 失败" >&2
        exit 1
    fi
    echo "  ✓ $sql_file 完成"
done

echo "所有 migrations 执行完成"
