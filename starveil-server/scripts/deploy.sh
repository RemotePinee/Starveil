#!/usr/bin/env bash
# 一键部署：构建后端与后台 → 同步 → 重启 → 自检。
#
# 用法：
#   DEPLOY_HOST=root@1.2.3.4 DEPLOY_DIR=/srv/starveil ADMIN_PASSWORD=xxx ./scripts/deploy.sh
#
# 设计原则：
#   - 构建在本地完成，服务器只收产物（不在服务器上装 Go/Node）
#   - 先同步再重启，重启后跑 /livez，失败立即非 0 退出，方便 CI 拦截
set -euo pipefail

HOST="${DEPLOY_HOST:?需要 DEPLOY_HOST（如 root@1.2.3.4）}"
DIR="${DEPLOY_DIR:-/srv/starveil}"
SSH_PORT="${DEPLOY_SSH_PORT:-22}"
SERVICE="${DEPLOY_SERVICE:-starveil}"
SKIP_SMOKE="${SKIP_SMOKE:-0}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "==> 构建后端"
go build -trimpath -ldflags "-s -w" -o bin/api ./cmd/api

echo "==> 构建后台"
(cd admin && npm ci --silent && npm run gate && npm run build)

echo "==> 同步后端"
ssh -p "$SSH_PORT" "$HOST" "mkdir -p $DIR/bin $DIR/data/uploads"
scp -P "$SSH_PORT" bin/api "$HOST:$DIR/bin/api.new"
ssh -p "$SSH_PORT" "$HOST" "mv $DIR/bin/api.new $DIR/bin/api && chmod +x $DIR/bin/api"

echo "==> 同步后台静态文件"
tar -C admin/dist -czf - . | ssh -p "$SSH_PORT" "$HOST" \
  "rm -rf $DIR/admin && mkdir -p $DIR/admin && tar -C $DIR/admin -xzf -"

echo "==> 重启服务"
ssh -p "$SSH_PORT" "$HOST" "systemctl restart $SERVICE && sleep 2 && systemctl is-active $SERVICE"

echo "==> 健康检查"
ssh -p "$SSH_PORT" "$HOST" "curl -fsS http://127.0.0.1:8080/livez >/dev/null"

if [ "$SKIP_SMOKE" != "1" ] && [ -n "${ADMIN_PASSWORD:-}" ]; then
  echo "==> 冒烟"
  BASE="http://127.0.0.1:8080" ADMIN_PASSWORD="$ADMIN_PASSWORD" go run ./tools/smoke
fi

echo "==> 完成"
