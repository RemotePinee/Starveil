#!/usr/bin/env bash
# 一键部署：构建 → 同步 → 迁移 → 重启 → 自检。
#
# 用法（默认只跑只读冒烟）：
#   DEPLOY_HOST=root@1.2.3.4 ./scripts/deploy.sh
# 连账号链路一起冒烟（用已有测试账号，不会新建账号）：
#   DEPLOY_HOST=root@1.2.3.4 SMOKE_WRITE=1 SMOKE_USER=tester SMOKE_PASSWORD=... ./scripts/deploy.sh
# 线上不部署运营后台（只有 C 端 + 接口）：
#   DEPLOY_HOST=root@1.2.3.4 WITH_ADMIN=0 ./scripts/deploy.sh
#   服务器 nginx 同时不要挂 /admin/，见 deploy/nginx.conf 里标了 ADMIN 的两段。
#
# 目录约定（deploy.sh / deploy/starveil.service / deploy/nginx.conf / docs/deploy.md 共用一套）：
#   $DEPLOY_DIR（默认 /srv/starveil-server）
#     ├── bin/api         后端二进制
#     ├── bin/migrate     迁移器：每次部署先跑它，再重启服务
#     ├── frontend/dist   一个 package 的产物：C 端在根，后台在 dist/admin/
#     ├── data/uploads    用户上传
#     └── .env            运行配置，chmod 600
#
# 设计原则：
#   - 构建在本地完成，服务器只收产物（不在服务器上装 Go/Node）
#   - 迁移先于重启：迁移失败直接中止，老进程继续按老 schema 提供服务
#   - 冒烟默认只读：写链路要 SMOKE_WRITE=1 显式开启
set -euo pipefail

HOST="${DEPLOY_HOST:?需要 DEPLOY_HOST（如 root@1.2.3.4）}"
DIR="${DEPLOY_DIR:-/srv/starveil-server}"
SSH_PORT="${DEPLOY_SSH_PORT:-22}"
SERVICE="${DEPLOY_SERVICE:-starveil}"
SMOKE_WRITE="${SMOKE_WRITE:-0}"
# 是否部署运营后台。线上没有后台时给 WITH_ADMIN=0：构建照常（后台与 C 端同包），
# 上传后从产物里删掉 dist/admin，nginx 的 ADMIN 段也不要挂。
WITH_ADMIN="${WITH_ADMIN:-1}"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

ssh_run() { ssh -p "$SSH_PORT" "$HOST" "$@"; }

# 产物的运行平台是 Linux 服务器；在 Windows/WSL 上打包时 GOOS 不显式给就会得到 .exe。
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0

echo "==> 构建后端、迁移器与冒烟工具"
go build -trimpath -ldflags "-s -w" -o bin/api ./cmd/api
go build -trimpath -ldflags "-s -w" -o bin/migrate ./cmd/migrate
go build -trimpath -ldflags "-s -w" -o bin/smoke ./tools/smoke

echo "==> 构建前端（C 端 + 后台同一个 package）"
(cd frontend && npm ci --silent && npm run gate && npm run build)

echo "==> 检查服务器目录与 .env"
ssh_run "test -f $DIR/.env || { echo '缺少 $DIR/.env：照 .env.example 建好后 chmod 600'; exit 1; }"
ssh_run "perm=\$(stat -c %a $DIR/.env); [ \"\$perm\" = 600 ] || echo \"    警告：$DIR/.env 权限是 \$perm，应为 600（内含数据库口令与支付密钥）\""
ssh_run "mkdir -p $DIR/bin $DIR/frontend $DIR/data/uploads"

echo "==> 同步二进制"
scp -P "$SSH_PORT" -q bin/api "$HOST:$DIR/bin/api.new"
scp -P "$SSH_PORT" -q bin/migrate "$HOST:$DIR/bin/migrate.new"
ssh_run "chmod +x $DIR/bin/api.new $DIR/bin/migrate.new && mv $DIR/bin/migrate.new $DIR/bin/migrate"

# 迁移在重启之前：失败时退出码非 0，脚本立刻停下，线上仍是老二进制 + 老 schema。
# 迁移只许新增、不许改历史文件（校验和对不上会直接报错），因此新老二进制能共存。
echo "==> 执行迁移"
ssh_run "set -a; . $DIR/.env; set +a; cd $DIR && ./bin/migrate"

echo "==> 同步前端静态文件（C 端 + 后台同一个 dist）"
tar -C frontend/dist -czf - . | ssh_run "rm -rf $DIR/frontend/dist && mkdir -p $DIR/frontend/dist && tar -C $DIR/frontend/dist -xzf -"
if [ "$WITH_ADMIN" = "0" ]; then
  ssh_run "rm -rf $DIR/frontend/dist/admin"
  echo "    WITH_ADMIN=0：已移除 dist/admin；nginx 的 ADMIN 段也要删"
fi

echo "==> 切换二进制并重启服务"
ssh_run "mv $DIR/bin/api.new $DIR/bin/api"
ssh_run "systemctl restart $SERVICE && sleep 2 && systemctl is-active $SERVICE"

echo "==> 健康检查"
ssh_run "curl -fsS http://127.0.0.1:8080/livez >/dev/null"
# /readyz 同时校验 DB 连通与 schema 版本：迁移没跟上时这里会 503。
ssh_run "curl -fsS http://127.0.0.1:8080/readyz >/dev/null"

# 冒烟在服务器上跑（127.0.0.1:8080），口令与测试账号走 stdin，不出现在命令行参数里。
echo "==> 冒烟（默认只读）"
if [ "$SMOKE_WRITE" = "1" ]; then
  echo "    SMOKE_WRITE=1：会登录后台与 SMOKE_USER 账号，不再是纯只读"
  SKIP_WRITE=0
else
  SKIP_WRITE=1
fi
scp -P "$SSH_PORT" -q bin/smoke "$HOST:$DIR/bin/smoke"
printf '%s\n' "${ADMIN_PASSWORD:-}" "${SMOKE_USER:-}" "${SMOKE_PASSWORD:-}" \
  | ssh_run "read -r ADMIN_PASSWORD; read -r SMOKE_USER; read -r SMOKE_PASSWORD
      export ADMIN_PASSWORD SMOKE_USER SMOKE_PASSWORD
      cd $DIR && ADMIN_USERNAME='${ADMIN_USERNAME:-admin}' SMOKE_SKIP_WRITE=$SKIP_WRITE BASE=http://127.0.0.1:8080 ./bin/smoke; rc=\$?
      rm -f $DIR/bin/smoke
      exit \$rc"

echo "==> 完成：$SERVICE 已上线（迁移 → 重启 → livez/readyz → 冒烟 全过）"
