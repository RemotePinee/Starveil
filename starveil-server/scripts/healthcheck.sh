#!/usr/bin/env bash
# 生产健康检查：存活/就绪 + API 延迟 + 磁盘 + 备份新鲜度 + nginx 5xx。
# 任一异常退出非 0，并可向 ALERT_WEBHOOK POST {"text":"..."}。
# 安装与 timer 见 deploy/starveil-health.* / docs/deploy.md §12.3。
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8080}"
ALERT_WEBHOOK="${ALERT_WEBHOOK:-}"
TIMEOUT="${HEALTH_TIMEOUT:-5}"
LATENCY_MAX_MS="${LATENCY_MAX_MS:-2000}"
DISK_MAX_PERCENT="${DISK_MAX_PERCENT:-85}"
APP_ROOT="${APP_ROOT:-/srv/starveil-server}"
BACKUP_DIR="${BACKUP_DIR:-/srv/backup/starveil/daily}"
BACKUP_MAX_AGE_HOURS="${BACKUP_MAX_AGE_HOURS:-36}"
ACCESS_LOG="${ACCESS_LOG:-/var/log/nginx/starveil.access.log}"
API_PROBE="${API_PROBE:-/api/v1.main/startup}"
API_SIGNATURE_SECRET="${API_SIGNATURE_SECRET:-}"
if [ -z "$API_SIGNATURE_SECRET" ] && [ -r "$APP_ROOT/.env" ]; then
  API_SIGNATURE_SECRET=$(set -a; . "$APP_ROOT/.env"; printf '%s' "${API_SIGNATURE_SECRET:-}")
fi

fail() {
  local msg="$1"
  echo "✗ $msg" >&2
  if [ -n "$ALERT_WEBHOOK" ]; then
    curl -fsS --max-time "$TIMEOUT" -H 'Content-Type: application/json' \
      -d "{\"text\":\"[Starveil] $msg\"}" "$ALERT_WEBHOOK" >/dev/null 2>&1 || true
  fi
  exit 1
}

# 1) 进程与 DB/schema
curl -fsS --max-time "$TIMEOUT" "$BASE/livez" >/dev/null || fail "livez 失败：$BASE"
curl -fsS --max-time "$TIMEOUT" "$BASE/readyz" >/dev/null || fail "readyz 失败（DB/schema）：$BASE"

# 2) 真实接口延迟（带 HMAC-SHA256 签名直探，同时验证签名门）
probe_url="$BASE$API_PROBE"
if [[ "$API_PROBE" == /api/* ]]; then
  [ -n "$API_SIGNATURE_SECRET" ] || fail "缺少 API_SIGNATURE_SECRET，无法签名探针：$API_PROBE"
  keytime=$(date +%s)
  probe_path="${API_PROBE%%\?*}"
  apikey=$(printf '%s\nGET\n%s' "$keytime" "$probe_path" \
    | openssl dgst -sha256 -hmac "$API_SIGNATURE_SECRET" | awk '{print $NF}')
  sep="?"
  [[ "$probe_url" == *\?* ]] && sep="&"
  probe_url="${probe_url}${sep}apikey=${apikey}&keytime=${keytime}"
fi
latency_s=$(curl -fsS --max-time "$TIMEOUT" -o /dev/null -w '%{time_total}' "$probe_url") \
  || fail "接口探针失败：$BASE$API_PROBE"
latency_ms=$(awk -v s="$latency_s" 'BEGIN { printf "%.0f", s * 1000 }')
[ "$latency_ms" -le "$LATENCY_MAX_MS" ] || fail "接口延迟 ${latency_ms}ms 超过 ${LATENCY_MAX_MS}ms"

# 3) 磁盘
disk_pct=$(df -P "$APP_ROOT" 2>/dev/null | awk 'NR==2 { gsub("%","",$5); print $5 }')
if [ -n "$disk_pct" ] && [ "$disk_pct" -ge "$DISK_MAX_PERCENT" ]; then
  fail "磁盘使用 ${disk_pct}% 超过 ${DISK_MAX_PERCENT}%"
fi

# 4) 备份新鲜度（目录不存在时跳过，避免首次部署误报）
if [ -d "$BACKUP_DIR" ] && [ -n "$(find "$BACKUP_DIR" -maxdepth 1 -name 'db-*.sql.gz' -print -quit 2>/dev/null)" ]; then
  latest=$(find "$BACKUP_DIR" -maxdepth 1 -name 'db-*.sql.gz' -printf '%T@\n' 2>/dev/null | sort -n | tail -1)
  now=$(date +%s)
  age_h=$(( (now - ${latest%.*}) / 3600 ))
  [ "$age_h" -le "$BACKUP_MAX_AGE_HOURS" ] || fail "最近备份已 ${age_h}h，超过 ${BACKUP_MAX_AGE_HOURS}h"
fi

# 5) nginx 最近 2000 条里的 5xx（日志不可读时跳过，不因权限误报）
if [ -r "$ACCESS_LOG" ]; then
  bad=$(tail -n 2000 "$ACCESS_LOG" 2>/dev/null | awk '$9 ~ /^5[0-9][0-9]$/ { n++ } END { print n+0 }')
  [ "$bad" -lt 5 ] || fail "nginx 最近 2000 条请求有 ${bad} 个 5xx"
fi

echo "✓ healthy: ${BASE} latency=${latency_ms}ms disk=${disk_pct:-?}%"
