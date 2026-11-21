#!/usr/bin/env bash
# MySQL + data/uploads + .env 每日备份。安装：
#   sudo install -m 700 scripts/backup.sh /usr/local/bin/starveil-backup.sh
#   sudo install -m 700 deploy/starveil-backup.service /etc/systemd/system/
#   sudo install -m 644 deploy/starveil-backup.timer /etc/systemd/system/
# 依赖 /etc/starveil/backup.cnf（只读备份账号，见 docs/deploy.md §12）。
set -euo pipefail

APP_DIR="${APP_DIR:-/srv/starveil-server}"
BACKUP_DIR="${BACKUP_DIR:-/srv/backup/starveil}"
CONF="${BACKUP_CONF:-/etc/starveil/backup.cnf}"
STAMP="$(date +%F)"
DAY_DIR="$BACKUP_DIR/daily"
MONTH_DIR="$BACKUP_DIR/monthly"
ALERT_WEBHOOK="${ALERT_WEBHOOK:-}"

alert() {
  [ -n "$ALERT_WEBHOOK" ] || return 0
  curl -fsS --max-time 5 -H 'Content-Type: application/json' \
    -d "{\"text\":\"[Starveil] $1\"}" "$ALERT_WEBHOOK" >/dev/null 2>&1 || true
}
trap 'alert "backup failed on $(hostname)"' ERR

[ -r "$CONF" ] || { alert "backup config missing: $CONF"; echo "缺少备份配置 $CONF（见 docs/deploy.md §12.1）" >&2; exit 1; }
mkdir -p "$DAY_DIR" "$MONTH_DIR"

# 1) 库：单事务一致性快照，含例行程序与触发器
mysqldump --defaults-extra-file="$CONF" \
  --single-transaction --quick --routines --triggers --events \
  --default-character-set=utf8mb4 starveil \
  | gzip -9 > "$DAY_DIR/db-$STAMP.sql.gz"

# 2) 上传目录（跨 release 共享）
tar -C "$APP_DIR" -czf "$DAY_DIR/uploads-$STAMP.tar.gz" data/uploads

# 3) 配置（目录已 700；含数据库口令与支付密钥）
cp "$APP_DIR/.env" "$DAY_DIR/env-$STAMP.bak"
chmod 600 "$DAY_DIR/env-$STAMP.bak"

# 4) 每月 1 号留一份月档
if [ "$(date +%d)" = "01" ]; then
  cp "$DAY_DIR/db-$STAMP.sql.gz" "$MONTH_DIR/db-$STAMP.sql.gz"
  cp "$DAY_DIR/uploads-$STAMP.tar.gz" "$MONTH_DIR/uploads-$STAMP.tar.gz"
fi

# 5) 保留策略
find "$DAY_DIR" -type f -mtime +14 -delete
find "$MONTH_DIR" -type f -mtime +180 -delete

# 6) 空文件等同于没备份
for f in "$DAY_DIR/db-$STAMP.sql.gz" "$DAY_DIR/uploads-$STAMP.tar.gz"; do
  [ -s "$f" ] || { echo "备份文件为空，检查 mysqldump/tar: $f" >&2; exit 1; }
done

echo "backup ok: $DAY_DIR/db-$STAMP.sql.gz"
