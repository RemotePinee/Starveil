# 部署手册

> 目标：一台装了 Nginx + MySQL 5.7/8.0 的机器，按本文件从零把一个可运营的后端跑起来。
> 所有路径、命令都对应本仓库的真实结构（Go 代码在 `starveil-server/`，前端——含后台——在 `starveil-server/frontend/`）。

## 1. 依赖

| 组件 | 版本 | 说明 |
|---|---|---|
| Go | 见 `starveil-server/go.mod` | 编译 `cmd/api`、`cmd/migrate`、`tools/smoke` |
| MySQL | 5.7+ / 8.0+ | 库 `starveil`，utf8mb4；排序规则由 `0034` 统一钉成 `utf8mb4_unicode_ci`（两个大版本都支持这个规则，所以迁移链能在 5.7 与 8.0 上跑同一套 SQL） |
| Redis | 7+ | 采集队列（可选；不配则采集页显示"未配置"，不影响客户端接口） |
| Nginx | 1.20+ | 反代 `/api/`、`/admin/api/`，托管 `/admin/` 与上传目录 |
| Node | 22 | 只在构建机上用（打前端产物：C 端 + 后台），服务器不需要 |

## 2. 目录约定（一套，不要再分叉）

应用根只有一个：**`/srv/starveil-server`**。

```
/srv/starveil-server
├── releases/
│   └── <release>/       # 每次部署独立目录：bin/{api,migrate,smoke} + frontend/dist
├── current -> releases/<release>   # 原子切换的当前版本；回滚只切 symlink
├── data/
│   └── uploads/         # 用户上传（头像、提现二维码），跨 release 共享，www-data 可写
└── .env                 # 运行配置，chmod 600
```

三个地方引用它，必须一致：

| 位置 | 引用方式 |
|---|---|
| `deploy/starveil.service` | `WorkingDirectory=/srv/starveil-server`、`ExecStart=/srv/starveil-server/current/bin/api` |
| `deploy/nginx.conf` | `alias /srv/starveil-server/current/frontend/dist/admin/`、`root /srv/starveil-server/current/frontend/dist` 与上传目录 |
| `scripts/deploy.sh` | `DEPLOY_DIR` 默认值；每次写 `releases/<release>` 后切 `current` |

> 历史坑：曾经同时存在 `/srv/starveil`（脚本）、`/srv/starveil-server`（unit）、`/srv/starveil-admin`（nginx）三套路径，
> 结果后台上传的图 404、静态文件也找不到。现在只有这一套。

## 3. 配置

全部走环境变量，**不要写进代码或仓库**。模板是 `starveil-server/.env.example`：

```bash
sudo -u www-data cp .env.example /srv/starveil-server/.env   # 在 starveil-server/ 下执行
sudo chmod 600 /srv/starveil-server/.env
sudo vi /srv/starveil-server/.env
```

`chmod 600` 不是可选项：这个文件里有数据库口令与易支付商户密钥，systemd 以 root 读取，
同机其它账号不应该能看。

写法约束（两个读取方——systemd 的 `EnvironmentFile=` 与 `deploy.sh` 的 `source`——都按这个来）：

- 一行一个 `KEY=VALUE`；
- 注释必须独占一行（行尾注释会被当成值的一部分）；
- 含 `&` 的 DSN 用双引号括起来（否则 `source` 会把它当后台执行）。

必填项：

| 键 | 说明 |
|---|---|
| `ENV` | `prod`。缺 `DB_DSN` / `ADMIN_PASSWORD` / `API_SIGNATURE_SECRET` 会直接拒绝启动 |
| `ADDR` | `127.0.0.1:8080`，只监听回环，公网由 nginx 反代 |
| `DB_DSN` | `user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4` |
| `ADMIN_USERNAME` / `ADMIN_PASSWORD` | 只在库里没有任何管理员时用于建号；建号后立刻在后台改口令 |
| `API_SIGNATURE_SECRET` | 客户端 `/api/v1.*` 强制 HMAC-SHA256 签名密钥（≥16 位，建议 `openssl rand -hex 32`），必须与客户端构建期密钥一致；同源 Web 不需要此密钥 |
| `STORAGE_DRIVER` | 可选：`local`（默认，写 `UPLOAD_DIR`，默认 `data/uploads`）或 `s3`（多机扩容对接 S3/OSS/COS/R2/MinIO，需补齐 `S3_ENDPOINT`/`S3_REGION`/`S3_BUCKET`/`S3_ACCESS_KEY`/`S3_SECRET_KEY`，无需改 nginx） |
| `EPAY_*` | 易支付商户参数，见第 9 节 |

超时项（`READ_TIMEOUT` 等）**必须带单位**：写 `30` 会被启动校验拒绝并指出是哪个键，
不会被静默替换成默认值。

后台可改的配置（短信网关、SSV 密钥、CDN 域名与密钥等）在**后台 → 站点设置**里填，
不要塞进 `.env`——那些是运营要随时改的。

## 4. 建库与迁移

```bash
mysql -uroot -p -e "CREATE DATABASE starveil DEFAULT CHARSET utf8mb4;"
cd starveil-server
DB_DSN="user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&charset=utf8mb4" go run ./cmd/migrate
```

- 迁移文件在 `migrations/`，文件名就是版本号（`0001_*.sql` 起，编号连续）；
- **不要手改已上线的迁移文件**：校验和对不上，迁移器会直接报错；
- `cmd/migrate` 幂等，重复跑只应用未执行的文件。

服务启动时会用迁移器校验一次 schema：库里存在未应用的迁移、有卡在 `running` 的版本
（上次迁移执行到一半失败）、或历史文件被改过，`cmd/api` 都拒绝启动并打印具体版本号。
所以**先迁移再重启**（`scripts/deploy.sh` 已经这么做）。

## 5. systemd

unit 文件是 `deploy/starveil.service`（下面命令都在 `starveil-server/` 下执行）：

```bash
sudo cp deploy/starveil.service /etc/systemd/system/starveil.service
sudo systemctl daemon-reload
# 只 enable，不 start：ExecStart 指向 current/bin/api，首次部署由 deploy.sh 切好 current 后再启动
sudo systemctl enable starveil
systemctl status starveil   # 首次部署前显示 inactive 是正常的
```

上传目录要给运行用户写权限：

```bash
sudo mkdir -p /srv/starveil-server/data/uploads
sudo chown -R www-data:www-data /srv/starveil-server/data
```

unit 里两个值有讲究：

- `EnvironmentFile=/srv/starveil-server/.env`：口令不落在 unit 里（unit 通常 644）；
- `TimeoutStopSec=40`：进程收到 SIGTERM 后先停接流量（≤15s 等在途请求），
  再等采集 worker 与调度器收尾（≤10s）。小于这个值，systemd 会在收尾途中 SIGKILL，
  采集任务就丢在队列里没人接手。

## 6. Nginx

站点配置是 `deploy/nginx.conf`（命令在 `starveil-server/` 下执行）：

```bash
sudo cp deploy/nginx.conf /etc/nginx/conf.d/starveil.conf
sudo mkdir -p /etc/nginx/snippets
sudo cp deploy/nginx-security-headers.conf /etc/nginx/snippets/starveil-security-headers.conf
sudo cp deploy/nginx-admin.conf /etc/nginx/snippets/starveil-admin.conf
sudo vi /etc/nginx/conf.d/starveil.conf           # 改 server_name 与证书路径
sudo vi /etc/nginx/snippets/starveil-admin.conf   # 加办公 IP / VPN 段到 allow
sudo nginx -t && sudo systemctl reload nginx
```

`starveil-admin.conf` 是单独 include 的后台段：`deploy.sh` 在 `WITH_ADMIN=0` 时把它备份并改成 404 段，
`WITH_ADMIN=1` 时恢复；不要把它和主配置合并回去。

每个 location 的作用（**一个都不能少**）：

| location | 作用 | 漏了会怎样 |
|---|---|---|
| `/api/` | 客户端主接口（App 里写死的前缀，同时承载 Web 端的 JSON 接口） | App 所有接口 404 |
| `/admin/api/` | 后台接口 | 后台登录 404 |
| `/admin/` | 后台前端，alias 到 `current/frontend/dist/admin`，SPA 回退 `index.html` | 后台白屏或刷新 404 |
| `/` | C 端 Web，root 到 `current/frontend/dist`，SPA 回退 `index.html` | 首页与搜索白屏或刷新 404 |
| `/assets/` | C 端 hash 资源；后台资源走 `/admin/assets/` | C 端白屏 |
| `/uploads/`、`/upload/` | 用户上传（两个前缀是历史契约） | 头像、提现二维码 404 |
| `/play/` | Web 分享页（服务端渲染，按线路判定直链/解析） | 网页播放全站 404 |
| `/watch/` | 站内播放页（SPA 路由，落在 `location /` 的回退里） | 解锁/弹幕/评论页 404 |
| `/play-static/` | 播放页静态资源（hls.js / play.js / play.css） | 播放页白屏、直链无法播放 |

另外四个必须显式设置的项：

- `ssl_certificate` / `ssl_certificate_key`：缺了 nginx 直接起不来；
- `/admin/api/` 的 `client_max_body_size 16m`：nginx 默认 1m，后台上传 12MB 会被 **413**；
- 所有 proxy location 的 `X-Forwarded-Proto $scheme`：后端靠它决定会话 cookie 是否带 `Secure`，
  漏了会在 https 站点下发非 Secure cookie；
- `.env` 里的 `TRUSTED_PROXIES`：填 nginx 所在地址（本机就是 `127.0.0.1/32`）。
  不填的话所有请求的客户端 IP 都是代理 IP，登录频控与审计全失真（进程启动时会 warn）。

### 线上不部署后台（`WITH_ADMIN=0`）

后台与 C 端是同一个 package、同一个 dist：构建一定包含 `dist/admin/`，是否对外由部署与 nginx 决定。
线上只要 API + C 端页面时：

```bash
DEPLOY_HOST=root@1.2.3.4 WITH_ADMIN=0 bash scripts/deploy.sh
```

`WITH_ADMIN=0` 会删除 release 里的 `frontend/dist/admin/`，并把
`/etc/nginx/snippets/starveil-admin.conf` 备份为 `.disabled` 后改写成 404 段，再 `nginx -t` + reload：
页面与 `/admin/api/` 在 nginx 层同时 404，不需要人工删配置。恢复后台时用 `WITH_ADMIN=1` 重新部署即可。
nginx 不由本机管理时给 `MANAGE_NGINX=0` 跳过这一步。

生产默认建议**保留后台但启用 `/admin/` 白名单**：只允许办公固定 IP 或 VPN 出口访问；
白名单在 `/etc/nginx/snippets/starveil-admin.conf` 的 `allow` 列表里配置，默认只放行本机；需要从办公网/VPN 访问时，显式加入实际出口 IP，不要默认放开整个私网。
管理员可在后台「管理员 → 我的两步验证」绑定 TOTP（Google Authenticator / 1Password）；
重置口令会同时清除该账号的 TOTP，用于手机丢失后的恢复。**即使启用 TOTP，也不要无白名单直接公网开放后台。**
若唯一管理员丢失了 Authenticator 且没有其他管理员可重置：在服务器上执行
`UPDATE admin_user SET totp_secret = '' WHERE username = '<账号>';`，登录后立即重新绑定；
这是数据库级应急操作，执行前确认 `admin_user` 表与账号名。

### 后台前端为什么要 `base: '/admin/'`

后台挂在 `/admin/` 下。`admin/vite.config.ts` 里的 `base: '/admin/'` 决定产物引用
`/admin/assets/*`；C 端在根路径，Vite 产物引用 `/assets/*`，两条 location 分开服务，
不会互相覆盖。两个入口同一个 `package.json` / `node_modules`，由 `npm run build` 依次构建：

```bash
cd starveil-server/frontend
npm ci && npm run gate && npm run build   # 先 dist/，再 dist/admin/
```

生产**不要**手工 `rsync` 覆盖 `current/frontend/dist`：那会在请求中途换文件、且没有回滚。
用 `scripts/deploy.sh` 创建 `releases/<release>` 后原子切 `current`。

C 端构建可注入观测端点（可选；不注入则所有上报静默）：

```bash
VITE_TELEMETRY_URL=https://telemetry.example.com/web npm run build
```

## 7. 上线自检

```bash
# 存活：进程能处理请求就 200，不碰 DB
curl -fsS http://127.0.0.1:8080/livez

# 就绪：DB 可 ping 且 schema 已跟到最新；不满足返回 503（不是 500）
curl -i http://127.0.0.1:8080/readyz

# 端到端冒烟（默认只读；API_SIGNATURE_SECRET 必须与服务端一致）
BASE=http://127.0.0.1:8080 API_SIGNATURE_SECRET='<签名密钥>' ADMIN_USERNAME=admin ADMIN_PASSWORD='<口令>' \
  SMOKE_SKIP_WRITE=1 go run ./tools/smoke
```

冒烟覆盖：`/livez`、`/readyz`、客户端公共接口、`v1.danmu`（先取一条真实影片再探一集弹幕）、后台登录与关键列表。
只读是默认姿势——工具**不会注册账号**；要跑账号链路，用已有的测试账号显式开启：

```bash
BASE=... SMOKE_SKIP_WRITE=0 SMOKE_USER=tester SMOKE_PASSWORD='<测试账号口令>' go run ./tools/smoke
```

`/readyz` 返回 503 时按顺序查：MySQL 是否可连 → `schema_migrations` 里是否有未应用的版本
（跑 `cmd/migrate` 再看）→ 是否有卡在 `running` 的记录（上次迁移中途失败，要人工核对）→
迁移文件是否被手改过（校验和不一致）。
Redis 挂了**不会**让 `/readyz` 变 503：采集队列不可用只影响采集页，客户端接口照常可用。

## 8. 一键部署

在 `starveil-server/` 下执行：

```bash
DEPLOY_HOST=root@your.host bash scripts/deploy.sh
```

可选变量：`DEPLOY_DIR`（默认 `/srv/starveil-server`）、`DEPLOY_SERVICE`（默认 `starveil`）、
`DEPLOY_SSH_PORT`（默认 22）、`DEPLOY_RELEASE`（默认时间戳 + git sha）、`DEPLOY_KEEP`（默认保留 5 个 release）、
`WITH_ADMIN=0`（移除本 release 的后台产物并把 nginx 后台段改为 404）、`MANAGE_NGINX=0`（不由本机改 nginx）、
`NGINX_ADMIN_CONF`（默认 `/etc/nginx/snippets/starveil-admin.conf`）、`ADMIN_USERNAME`、`ADMIN_PASSWORD`（自检用）。

脚本顺序（任何一步失败立即非 0 退出）：

1. 本地交叉编译 `GOOS=linux` 的 `bin/api`、`bin/migrate`、`bin/smoke`；
2. 本地 `npm ci && npm run gate && npm run build` 打前端产物（C 端 + 后台，同一个 dist）；
3. 检查服务器上的 `.env` 存在且权限严格是 600（不是 600 直接拒绝部署）；
4. 上传到 `releases/<release>/{bin,frontend/dist}`，**不碰正在服务的 current**；
5. 从新 release 跑 `bin/migrate`（失败就停，线上仍是老二进制 + 老 schema）；
6. `mv -T` 原子切换 `current` → 重启 → 等 `/livez` 与 `/readyz`；
7. 冒烟：默认 `SMOKE_SKIP_WRITE=1`（只读，不建账号）；失败自动切回上一 release。要跑账号链路：

```bash
DEPLOY_HOST=root@your.host SMOKE_WRITE=1 SMOKE_USER=tester SMOKE_PASSWORD='<口令>' bash scripts/deploy.sh
```

冒烟工具随 release 上传到 `releases/<release>/bin/smoke`，不写入 `current/bin`；旧 release 清理时一并删除。
注意：迁移是"先迁移再切 current"。如果迁移成功而新版本健康检查失败，脚本会自动切回上一 release；
回滚只回应用，不回数据库（迁移只做加法，上一版二进制仍能工作）。
手动回滚时切回上一个 release 再重启：

```bash
ls -1dt /srv/starveil-server/releases/*
sudo -u root ln -sfn /srv/starveil-server/releases/<上一个> /srv/starveil-server/current.next
sudo mv -Tf /srv/starveil-server/current.next /srv/starveil-server/current
sudo systemctl restart starveil
curl -fsS http://127.0.0.1:8080/readyz
```

## 9. CI

CI 只有一份，在**仓库根**：`.github/workflows/server.yml`。

路径过滤 `starveil-server/**`，四个 job：

- `gate`：gofmt + 文件规模 + vet + 单测；
- `race`：`go test -race ./...`；
- `lint`：golangci-lint（版本锁在 workflow 里的 `v2.14.0`）；
- `web`：`npm ci` + `npm run gate` + `npm run build` + Playwright E2E。

lint 刻意不用 `golangci-lint-action`：v6 只认 golangci-lint v1，配 v2 会失败；
workflow 里直接下载锁定版本的二进制。

本地等价命令：`make verify`（gate + lint + web-gate）。

## 10. 多实例边界

定时任务调度器已用 MySQL 会话咨询锁选主：每一轮 tick 先 `GET_LOCK('starveil:scheduler', 0)`，
拿到锁的实例执行订单治理、日对账与 `cron_task`，其余实例本轮跳过。锁随连接断开自动释放，
进程崩溃不会永久占着调度权；多实例不会重复执行定时任务。

仍需注意：

- **上传文件落本机 `data/uploads`**。同机多进程共享；跨主机扩容必须把上传目录换成共享存储/对象存储，
  否则 A 实例上传的图在 B 实例 404。
- `deploy.sh` 仍然按单机发布（切 `current` 后 `systemctl restart`），有几秒停机；
  它不是滚动发布/零停机方案。
- 采集 worker 用 Redis `BRPOP` 抢任务，多实例安全；API 会话在 MySQL，多个实例共享。

## 11. 支付回调

> **必须先开通订单查询接口（`api.php?act=order`），否则回调全部会被拒绝、对账也跑不动。**
>
> 本服务收到回调后不只信验签与金额，还要主动向平台查一次单确认真收到钱（防伪造回调、
> 防串单）。查不到结论时一律回 `fail` 并记 `reject:query-failed`——这是有意的：
> 宁可不发权益，也不能凭一条伪造的 GET 就把会员送出去。
> 部分易支付定制版**默认没开** `act=order`，这类部署的症状是"每一个回调都被拒"：
> `payment_log` 里成片 `reject:query-failed`，用户付了钱拿不到权益。
> 日对账（`reconcile_diff`）走的是同一个查单接口，没开就一条都核不动。
> 上线前用**一个不存在的单号**手工查一次，能返回结构正确的 JSON 才算开通。

1. 易支付后台把异步通知地址填成 `EPAY_NOTIFY_URL`（`https://<域名>/api/v1.Payment/notify`）；
2. 本服务处理回调时的顺序是：解析白名单 → 验签 → 金额比对（本地 `order.amount_cents`）
   → **主动查单** → 幂等更新 → 发权益；任一步失败回 `fail`；
3. 每条回调都写 `payment_log`，出问题先查这张表。

> **单集解锁价与试看时长**：两者都只有一个来源——后台「运营设置 → 付费墙与试看」里的
> `episode_points`（单集所需积分）与 `trysee_minutes`（试看分钟数）。
> 影片级的 `vod.episode_price_points` / `vod.try_see_seconds` 已在迁移 0060 删除：
> 它们没有任何后台入口，只能手改库，等于没有校验也没有审计记录的收费旋钮。
> 要按片定价，先把后台入口与越界校验做出来，再加列。

## 12. 备份与恢复

要备三样：MySQL 库、`data/uploads`、`.env`（后台口令与支付密钥丢了要重配）。

### 12.1 备份脚本

```bash
sudo install -d -m 700 /srv/backup/starveil
sudo install -d -m 700 /etc/starveil
```

备份账号（只读权限就够，不要用 root）：

```bash
mysql -uroot -p <<'SQL'
CREATE USER IF NOT EXISTS 'starveil_backup'@'localhost' IDENTIFIED BY '<强口令>';
GRANT SELECT, SHOW VIEW, TRIGGER, EVENT, LOCK TABLES ON starveil.* TO 'starveil_backup'@'localhost';
FLUSH PRIVILEGES;
SQL

sudo install -m 600 /dev/null /etc/starveil/backup.cnf
sudo tee /etc/starveil/backup.cnf >/dev/null <<'EOF'
[client]
user=starveil_backup
password=<强口令>
host=127.0.0.1
EOF
```

仓库已提供 `scripts/backup.sh`（内容就是下面这份，含单事务快照、uploads、.env、保留策略与空文件校验），直接安装：

```bash
sudo install -m 700 scripts/backup.sh /usr/local/bin/starveil-backup.sh
sudo /usr/local/bin/starveil-backup.sh && ls -lh /srv/backup/starveil/daily
```

```bash
#!/usr/bin/env bash
set -euo pipefail

APP_DIR=/srv/starveil-server
BACKUP_DIR=/srv/backup/starveil
STAMP="$(date +%F)"
DAY_DIR="$BACKUP_DIR/daily"
MONTH_DIR="$BACKUP_DIR/monthly"
mkdir -p "$DAY_DIR" "$MONTH_DIR"

# 1) 库：单事务一致性快照，含例行程序与触发器
mysqldump --defaults-extra-file=/etc/starveil/backup.cnf \
  --single-transaction --quick --routines --triggers --events \
  --default-character-set=utf8mb4 starveil \
  | gzip -9 > "$DAY_DIR/db-$STAMP.sql.gz"

# 2) 上传目录
tar -C "$APP_DIR" -czf "$DAY_DIR/uploads-$STAMP.tar.gz" data/uploads

# 3) 配置（含口令，目录已 700）
cp "$APP_DIR/.env" "$DAY_DIR/env-$STAMP.bak"

# 4) 每月 1 号留一份月档，再按保留策略清理
if [ "$(date +%d)" = "01" ]; then
  cp "$DAY_DIR/db-$STAMP.sql.gz" "$MONTH_DIR/db-$STAMP.sql.gz"
  cp "$DAY_DIR/uploads-$STAMP.tar.gz" "$MONTH_DIR/uploads-$STAMP.tar.gz"
fi
find "$DAY_DIR" -type f -mtime +14 -delete      # 日备留 14 天
find "$MONTH_DIR" -type f -mtime +180 -delete   # 月备留 6 个月

# 5) 备份完整性：空文件等同于没备份
for f in "$DAY_DIR/db-$STAMP.sql.gz" "$DAY_DIR/uploads-$STAMP.tar.gz"; do
  [ -s "$f" ] || { echo "备份文件为空，检查 mysqldump/tar: $f" >&2; exit 1; }
done
```

### 12.2 定时执行（systemd timer）

仓库已带同一份脚本与 unit，直接安装：

```bash
sudo install -m 700 scripts/backup.sh /usr/local/bin/starveil-backup.sh
sudo install -m 644 deploy/starveil-backup.service /etc/systemd/system/
sudo install -m 644 deploy/starveil-backup.timer   /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now starveil-backup.timer
systemctl list-timers starveil-backup.timer
```

默认每天 03:10 执行。若坚持用 cron，等价条目：

```cron
# 每天 03:10 全量备份（含库、uploads、.env），保留策略在脚本里
10 3 * * * /usr/local/bin/starveil-backup.sh >> /var/log/starveil-backup.log 2>&1

# 每周日凌晨 04:20 清理半年前的孤立上传文件（先看输出，再删 -print 后的动作）
20 4 * * 0 find /srv/starveil-server/data/uploads -type f -mtime +180 -print | head -50 >> /var/log/starveil-uploads.log 2>&1
```

> `uploads/` 里的文件删了不可恢复，且可能有库里仍引用的旧头像。上面的任务只**打印**候选清单；
> 确认清单里没有在用的文件后，把 `-print` 换成 `-delete`。不要一上来就删。

### 12.3 健康检查与告警

仓库带最小健康检查（`/livez` + `/readyz`），可接任意接收 `{"text":"..."}` 的 webhook：

```bash
sudo install -m 755 scripts/healthcheck.sh /usr/local/bin/starveil-healthcheck.sh
sudo install -m 644 deploy/starveil-health.service /etc/systemd/system/
sudo install -m 644 deploy/starveil-health.timer   /etc/systemd/system/
sudo install -d -m 700 /etc/starveil
sudo tee /etc/starveil/health.env >/dev/null <<'EOF'
BASE=https://your.domain
ALERT_WEBHOOK=https://hooks.example.com/your-webhook
# 若定时任务运行账号无权读取 /srv/starveil-server/.env，需在此同步填写服务端同款签名密钥
API_SIGNATURE_SECRET=
EOF
sudo chmod 600 /etc/starveil/health.env
sudo systemctl daemon-reload
sudo systemctl enable --now starveil-health.timer
```

健康检查覆盖：`/livez`、`/readyz`、`/api/v1.main/startup` 延迟（默认 2000ms）、
`/srv/starveil-server` 磁盘使用率（默认 85%）、最近备份文件年龄（默认 36h）、
nginx 最近 2000 条里的 5xx（≥5 条告警）。可用 `LATENCY_MAX_MS` / `DISK_MAX_PERCENT` /
`BACKUP_MAX_AGE_HOURS` / `ACCESS_LOG` 覆盖。它仍只是单机探针；长期趋势、调用链与
外部可用性监控应接独立的 uptime/APM 系统。

### 12.4 恢复演练（每月一次，恢复到一个一次性库）

```bash
# 1) 建演练库
mysql -uroot -p -e "DROP DATABASE IF EXISTS starveil_restore; CREATE DATABASE starveil_restore DEFAULT CHARSET utf8mb4;"

# 2) 灌进去（备份文件里的库名是 starveil，必须显式指定目标库）
gunzip -c /srv/backup/starveil/daily/db-<日期>.sql.gz | mysql -uroot -p starveil_restore

# 3) 与生产对几个关键数：对不上说明备份不可用
for t in vod account orders schema_migrations; do
  mysql -uroot -p -N -e "SELECT '$t', COUNT(*) FROM starveil.$t;"
  mysql -uroot -p -N -e "SELECT '$t', COUNT(*) FROM starveil_restore.$t;"
done

# 4) uploads 也要能解开
mkdir -p /tmp/uploads-check && tar -xzf /srv/backup/starveil/daily/uploads-<日期>.tar.gz -C /tmp/uploads-check
find /tmp/uploads-check -type f | wc -l   # 与生产 data/uploads 的文件数对比

# 5) 演练库用完即删
mysql -uroot -p -e "DROP DATABASE starveil_restore;"
```

**真正灾难恢复**（生产库丢了）的顺序：

```bash
sudo systemctl stop starveil                       # 先停服务，避免半恢复状态被写入
mysql -uroot -p -e "DROP DATABASE starveil; CREATE DATABASE starveil DEFAULT CHARSET utf8mb4;"
gunzip -c /srv/backup/starveil/daily/db-<日期>.sql.gz | mysql -uroot -p starveil
sudo tar -xzf /srv/backup/starveil/daily/uploads-<日期>.tar.gz -C /srv/starveil-server
sudo chown -R www-data:www-data /srv/starveil-server/data
cd starveil-server && DB_DSN='...' go run ./cmd/migrate   # 备份之后又发了新版迁移时补齐
sudo systemctl start starveil && curl -fsS http://127.0.0.1:8080/readyz
```

> 备份与库放在同一块盘上，盘坏了两个一起没。有条件就把 `/srv/backup` 同步到另一台机器
> （`rsync -a --delete /srv/backup/starveil/ backup@your.host:/srv/backup/starveil/`）或对象存储。

## 13. 常见故障

| 现象 | 原因与处理 |
|---|---|
| 后台白屏、控制台 `/admin/assets/*.js` 404 | 产物没用 `base=/admin/` 构建，或 nginx alias 没指向 `current/frontend/dist/admin/`，或 current 没切到新 release。重新 `deploy.sh` 并按第 6 节核对 |
| 后台上传图片返回 413 | `/admin/api/` 的 `client_max_body_size` 还是默认 1m |
| `/readyz` 返回 503 | DB 不可连，或 schema 落后（跑 `cmd/migrate`）；响应体 `msg` 是"服务异常"，细节看 `journalctl -u starveil` |
| 重启后立刻又挂 | `.env` 写错被配置校验拒绝，`journalctl` 里会点名具体键（例如 `READ_TIMEOUT 不是合法时长`、`prod 环境必须配置 API_SIGNATURE_SECRET`） |
| 登录后刷新又掉登录 | 反代没传 `X-Forwarded-Proto`，cookie 的 Secure 标志与实际协议不一致 |
| `/api/v1.*` 返回 403（缺少接口签名 / 签名校验失败 / 已过期） | 按顺序核对：① 服务端 `.env` 的 `API_SIGNATURE_SECRET` 与客户端构建期密钥是否一致；② 客户端是否为旧版 MD5 老包或尚未在 macOS 同步的 iOS 包；③ 设备或服务器系统时钟偏差是否超过 ±5 分钟；④ Web 端确认 nginx 已传 `Host` 与 `X-Forwarded-Proto`（用于同源浏览器校验） |

## 14. 接口签名与对象存储升级注意事项

升级到「服务端强制 HMAC-SHA256 签名门 + 统一 `storage.Store` 存储抽象」版本前，逐条核对以下影响面与动作：

### 14.1 零影响项（升级后立即可用）

- **单机上传存储**：默认 `STORAGE_DRIVER=local`（`UPLOAD_DIR=data/uploads`），历史磁盘文件、`/uploads/` 与 `/upload/` 路径、提现收款码属主校验与 nginx 配置完全不变。
- **运营后台（`/admin/`、`/admin/api/`）**：不经过 `/api/` 签名门，不受影响。
- **C 端 Web 网页**：首页、播放页 `/play/`、预告片代理流 `/api/v1.vod/trailerStream`、扫码登录与 AI 助手 SSE 由服务端校验同源浏览器头（`Origin` / `Referer` / `Sec-Fetch-Site`）自动放行，前端严禁打包密钥。
- **外部回调与公开清单**：`v1.Payment/notify`、`v1.Payment/return`、`v1.user/pay`、`v1.ad/ssv`、`v1.main/iosSource.json`、`v1.main/iosManifest.plist` 已列入白名单。
- **自动化部署与巡检**：`scripts/deploy.sh`、`tools/smoke`、`scripts/healthcheck.sh` 已自动读取 `API_SIGNATURE_SECRET` 计算签名。

### 14.2 强制变更与上线前必做动作（不留老签名兼容模式）

1. **服务端 `.env` 补齐 `API_SIGNATURE_SECRET`**：至少 16 位随机串（推荐 `openssl rand -hex 32`）；`ENV=prod` 缺失将拒绝启动。若 `starveil-health.timer` 运行账号无权读取 `/srv/starveil-server/.env`，同步写入 `/etc/starveil/health.env`。
2. **Android 必须同步密钥并重新打包**：
   - 老版本 APK 发的是旧版 MD5，服务端上线后会直接 **403**。
   - 在 CI 环境变量 `STARVEIL_API_SIGNATURE_SECRET` 或本地 `local.properties` 的 `starveil.apiSignatureSecret` 填入与服务端完全一致的密钥后重新打包；Release 构建缺此项会直接阻断，Debug 不填虽可编译但连线上同样会 403。
   - 拦截器已限定仅对后端同 host `/api/` 路径签名，不会把签名参数发往第三方解析站或官方弹幕域名。
3. **iOS 需在 macOS 同步改造后重新打包**：
   - 未改造的 iOS 客户端发旧签名会被服务端 **403** 拦截。
   - 在 macOS 环境完成三步并跑通 `./starveil-ios/scripts/gate.sh`：① `starveil-ios/App/Config/Local.xcconfig` 增加 `STARVEIL_API_SIGNATURE_SECRET` 经构建配置注入；② `ApiSignature` 改为 `CryptoKit.HMAC<SHA256>`，对 `"<keytime>\n<UPPER_METHOD>\n<PATH>"` 输出 64 位小写 hex（跨端校验向量：`("test-secret", "GET", "/api/v1.vod", 1700000000)` → `94da044dfb0153fb24c43a94982f4c310bdddc2cadaf0542fd611a6282ead1d6`）；③ 拦截器仅对同 host `/api/` 路径注入 `apikey` / `keytime`。
4. **手工调试口径变化**：裸 `curl http://127.0.0.1:8080/api/v1.*` 会返回 403（`/livez`、`/readyz` 仍可直接 `curl`）；接口验证请使用 `API_SIGNATURE_SECRET=... go run ./tools/smoke`。
5. **切换多机对象存储（`STORAGE_DRIVER=s3`）前的数据迁移**：若从单机 `local` 切换至 S3/OSS/COS/R2/MinIO，需先把本机 `data/uploads/` 现有文件按原相对路径（`YYYYMM/...`、`avatar/...`、`withdraw/...`）同步到目标 Bucket，再在 `.env` 启用 `STORAGE_DRIVER=s3` 与 `S3_*`；nginx 保持将 `/uploads/` 与 `/upload/` 反代到 Go（切勿改成本地 `alias`，否则既读不到对象存储也会暴露提现收款码）。
