#!/usr/bin/env bash
# 一键生产部署：构建 → 上传新 release → 迁移 → 原子切 symlink → 健康检查 → 冒烟 → 清理旧版本。
#
# 用法（默认只跑只读冒烟）：
#   DEPLOY_HOST=root@1.2.3.4 bash scripts/deploy.sh
# 连账号链路一起冒烟（用已有测试账号，不会新建账号）：
#   DEPLOY_HOST=root@1.2.3.4 SMOKE_WRITE=1 SMOKE_USER=tester SMOKE_PASSWORD=... bash scripts/deploy.sh
# 线上不部署运营后台（产物移除 dist/admin；nginx 的 ADMIN 段仍需按 deploy/nginx.conf 注释处理）：
#   DEPLOY_HOST=root@1.2.3.4 WITH_ADMIN=0 bash scripts/deploy.sh
#
# 目录约定（deploy.sh / deploy/starveil.service / deploy/nginx.conf / docs/deploy.md 共用一套）：
#   $DEPLOY_DIR（默认 /srv/starveil-server）
#     ├── releases/<release>/bin/{api,migrate,smoke}
#     ├── releases/<release>/frontend/dist
#     ├── current -> releases/<release>
#     ├── data/uploads    用户上传（跨 release 共享）
#     └── .env            运行配置，chmod 600
#
# 发布原则：
#   - 新版本先落到独立 releases/<release>，不碰正在服务的目录
#   - 迁移在切流前跑；失败则停在这里，旧 release 继续服务
#   - symlink 用 mv -T 原子替换；重启后 livez/readyz/冒烟任一失败自动切回上一版
set -euo pipefail

HOST="${DEPLOY_HOST:?需要 DEPLOY_HOST（如 root@1.2.3.4）}"
DIR="${DEPLOY_DIR:-/srv/starveil-server}"
SSH_PORT="${DEPLOY_SSH_PORT:-22}"
SERVICE="${DEPLOY_SERVICE:-starveil}"
SMOKE_WRITE="${SMOKE_WRITE:-0}"
WITH_ADMIN="${WITH_ADMIN:-1}"
KEEP="${DEPLOY_KEEP:-5}"
MANAGE_NGINX="${MANAGE_NGINX:-1}"
NGINX_ADMIN_CONF="${NGINX_ADMIN_CONF:-/etc/nginx/snippets/starveil-admin.conf}"
REL="${DEPLOY_RELEASE:-$(date +%Y%m%d-%H%M%S)-$(git rev-parse --short HEAD 2>/dev/null || echo local)}"
[[ "$REL" =~ ^[A-Za-z0-9._-]+$ ]] || { echo "DEPLOY_RELEASE 只能包含字母、数字、点、下划线、连字符" >&2; exit 1; }
REL_DIR="$DIR/releases/$REL"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

ssh_run() { ssh -p "$SSH_PORT" "$HOST" "$@"; }

# manage_nginx_admin 让 WITH_ADMIN 真正生效：
#   - 1：保留/安装 starveil-admin.conf（已存在则不覆盖，保留自定义 IP 白名单）
#   - 0：备份并清空该 include，nginx 层同时关掉 /admin/ 与 /admin/api/
# MANAGE_NGINX=0 可跳过（例如 nginx 不在本机、由别的系统管理）。
manage_nginx_admin() {
  if [ "$MANAGE_NGINX" != "1" ]; then
    echo "    MANAGE_NGINX=0：跳过 nginx 后台开关"
    return 0
  fi
  local conf_dir
  conf_dir="$(dirname "$NGINX_ADMIN_CONF")"
  ssh_run "mkdir -p '$conf_dir'"
  if [ "$WITH_ADMIN" = "0" ]; then
    ssh_run "if [ -s '$NGINX_ADMIN_CONF' ] && [ ! -f '$NGINX_ADMIN_CONF.disabled' ]; then mv -f '$NGINX_ADMIN_CONF' '$NGINX_ADMIN_CONF.disabled'; fi"
    scp -P "$SSH_PORT" -q deploy/nginx-admin-disabled.conf "$HOST:$NGINX_ADMIN_CONF"
  else
    if ssh_run "test -s '$NGINX_ADMIN_CONF.disabled'"; then
      ssh_run "mv -f '$NGINX_ADMIN_CONF.disabled' '$NGINX_ADMIN_CONF'"
    elif ! ssh_run "test -s '$NGINX_ADMIN_CONF'"; then
      scp -P "$SSH_PORT" -q deploy/nginx-admin.conf "$HOST:$NGINX_ADMIN_CONF"
    fi
  fi
  ssh_run "nginx -t && systemctl reload nginx"
  echo "    nginx 后台段已按 WITH_ADMIN=$WITH_ADMIN 应用"
}

switch_to() {
  ssh_run "ln -sfn '$1' '$DIR/current.next' && mv -Tf '$DIR/current.next' '$DIR/current'"
}

restart_and_check() {
  ssh_run "systemctl restart '$SERVICE'"
  for _ in $(seq 1 30); do
    if ssh_run "curl -fsS http://127.0.0.1:8080/livez >/dev/null && curl -fsS http://127.0.0.1:8080/readyz >/dev/null"; then
      return 0
    fi
    sleep 1
  done
  return 1
}

rollback() {
  echo "!! 新版本健康检查失败，回滚到上一 release" >&2
  if [ -n "$PREV" ]; then
    switch_to "$PREV"
    if restart_and_check; then
      echo "   已回滚并恢复服务：$PREV" >&2
    else
      echo "   回滚后仍不健康，请立刻人工介入：$PREV" >&2
    fi
  else
    echo "   没有上一版本可回滚，停止新服务避免带病上线" >&2
    ssh_run "systemctl stop '$SERVICE'" || true
  fi
  exit 1
}

# 产物运行平台是 Linux；在 Windows/WSL 上打包时 GOOS 不显式给就会得到 .exe。
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0

echo "==> 构建后端、迁移器与冒烟工具"
go build -trimpath -ldflags "-s -w" -o bin/api ./cmd/api
go build -trimpath -ldflags "-s -w" -o bin/migrate ./cmd/migrate
go build -trimpath -ldflags "-s -w" -o bin/smoke ./tools/smoke

echo "==> 构建前端（C 端 + 后台同一个 package）"
(cd frontend && npm ci --silent && npm run gate && npm run build)

echo "==> 预检服务器目录与 .env"
ssh_run "test -f '$DIR/.env' || { echo '缺少 $DIR/.env：照 .env.example 建好后 chmod 600'; exit 1; }"
ssh_run "perm=\$(stat -c %a '$DIR/.env'); [ \"\$perm\" = 600 ] || { echo '拒绝部署：$DIR/.env 权限是 '\$perm'，必须是 600（内含数据库口令与支付密钥）'; exit 1; }"
ssh_run "mkdir -p '$DIR/releases' '$DIR/data/uploads' '$REL_DIR/bin' '$REL_DIR/frontend'"

echo "==> 上传 release：$REL"
scp -P "$SSH_PORT" -q bin/api "$HOST:$REL_DIR/bin/api"
scp -P "$SSH_PORT" -q bin/migrate "$HOST:$REL_DIR/bin/migrate"
scp -P "$SSH_PORT" -q bin/smoke "$HOST:$REL_DIR/bin/smoke"
ssh_run "chmod +x '$REL_DIR/bin/api' '$REL_DIR/bin/migrate' '$REL_DIR/bin/smoke'"

echo "==> 同步前端静态文件到 release"
tar -C frontend/dist -czf - . | ssh_run "mkdir -p '$REL_DIR/frontend/dist' && tar -C '$REL_DIR/frontend/dist' -xzf -"
if [ "$WITH_ADMIN" = "0" ]; then
  ssh_run "rm -rf '$REL_DIR/frontend/dist/admin'"
  echo "    WITH_ADMIN=0：已移除本 release 的 dist/admin；nginx 的 ADMIN 段请按注释删除"
fi

echo "==> 执行迁移（在切流前；失败则旧 release 继续服务）"
ssh_run "set -a; . '$DIR/.env'; set +a; cd '$DIR' && '$REL_DIR/bin/migrate'"

ssh_run "if [ -e '$DIR/current' ] && [ ! -L '$DIR/current' ]; then mv '$DIR/current' '$DIR/current.legacy'; fi"
PREV="$(ssh_run "readlink -f '$DIR/current' 2>/dev/null || true")"
echo "==> 原子切换 current -> releases/$REL"
switch_to "$REL_DIR"

echo "==> 重启并等待 livez/readyz"
if ! restart_and_check; then
  rollback
fi

# 冒烟在服务器上跑（127.0.0.1:8080），口令与测试账号走 stdin，不出现在命令行参数里。
echo "==> 冒烟（默认只读）"
if [ "$SMOKE_WRITE" = "1" ]; then
  echo "    SMOKE_WRITE=1：会登录后台与 SMOKE_USER 账号，不再是纯只读"
  SKIP_WRITE=0
else
  SKIP_WRITE=1
fi
if ! printf '%s\n' "${ADMIN_PASSWORD:-}" "${SMOKE_USER:-}" "${SMOKE_PASSWORD:-}" \
  | ssh_run "API_SIGNATURE_SECRET=\$(set -a; . '$DIR/.env'; printf '%s' \"\${API_SIGNATURE_SECRET:-}\")
      read -r ADMIN_PASSWORD; read -r SMOKE_USER; read -r SMOKE_PASSWORD
      export ADMIN_PASSWORD SMOKE_USER SMOKE_PASSWORD API_SIGNATURE_SECRET
      cd '$DIR' && ADMIN_USERNAME='${ADMIN_USERNAME:-admin}' SMOKE_SKIP_WRITE=$SKIP_WRITE BASE=http://127.0.0.1:8080 '$REL_DIR/bin/smoke'"; then
  rollback
fi

echo "==> 应用 nginx 后台开关（WITH_ADMIN=$WITH_ADMIN）"
manage_nginx_admin

echo "==> 清理旧 release（保留最近 $KEEP 个）"
ssh_run "ls -1dt '$DIR/releases'/* 2>/dev/null | tail -n +$((KEEP + 1)) | xargs -r rm -rf"

echo "==> 完成：$SERVICE 已上线 release=$REL（迁移 → 切流 → livez/readyz → 冒烟 全过）"
