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
├── bin/
│   ├── api              # 后端二进制（deploy.sh 上传）
│   └── migrate          # 迁移器（deploy.sh 上传，每次部署先跑）
├── frontend/
│   └── dist/            # 一个 package 的产物：C 端在根（vite base=/），后台在 dist/admin/（base=/admin/）
├── data/
│   └── uploads/         # 用户上传（头像、提现二维码），www-data 可写
└── .env                 # 运行配置，chmod 600
```

三个地方引用它，必须一致：

| 位置 | 引用方式 |
|---|---|
| `deploy/starveil.service` | `WorkingDirectory=` / `ExecStart=` |
| `deploy/nginx.conf` | `alias /srv/starveil-server/frontend/dist/admin/`、`root /srv/starveil-server/frontend/dist` 与上传目录 |
| `scripts/deploy.sh` | `DEPLOY_DIR` 默认值 |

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
| `ENV` | `prod`。缺 `DB_DSN` / `ADMIN_PASSWORD` 会直接拒绝启动 |
| `ADDR` | `127.0.0.1:8080`，只监听回环，公网由 nginx 反代 |
| `DB_DSN` | `user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4` |
| `ADMIN_USERNAME` / `ADMIN_PASSWORD` | 只在库里没有任何管理员时用于建号；建号后立刻在后台改口令 |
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
sudo systemctl enable --now starveil
systemctl status starveil   # 查看状态；日志：journalctl -u starveil -f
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
sudo vi /etc/nginx/conf.d/starveil.conf   # 改 server_name 与证书路径
sudo nginx -t && sudo systemctl reload nginx
```

每个 location 的作用（**一个都不能少**）：

| location | 作用 | 漏了会怎样 |
|---|---|---|
| `/api/` | 客户端主接口（App 里写死的前缀，同时承载 Web 端的 JSON 接口） | App 所有接口 404 |
| `/admin/api/` | 后台接口 | 后台登录 404 |
| `/admin/` | 后台前端，alias 到 `frontend/dist/admin`，SPA 回退 `index.html` | 后台白屏或刷新 404 |
| `/` | C 端 Web，root 到 `frontend/dist`，SPA 回退 `index.html` | 首页与搜索白屏或刷新 404 |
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
DEPLOY_HOST=root@1.2.3.4 WITH_ADMIN=0 ./scripts/deploy.sh
```

`WITH_ADMIN=0` 会在上传后删除服务器上的 `frontend/dist/admin/`（构建照常，不产生第二套流程）。
nginx 侧把 `deploy/nginx.conf` 里 `ADMIN 段开始/结束` 之间的两段（`/admin/api/` 与 `/admin/`）
整段删掉再 reload；否则后台接口仍然对公网可达。删除不影响冒烟：冒烟直连 `127.0.0.1:8080`。

### 后台前端为什么要 `base: '/admin/'`

后台挂在 `/admin/` 下。`admin/vite.config.ts` 里的 `base: '/admin/'` 决定产物引用
`/admin/assets/*`；C 端在根路径，Vite 产物引用 `/assets/*`，两条 location 分开服务，
不会互相覆盖。两个入口同一个 `package.json` / `node_modules`，由 `npm run build` 依次构建：

```bash
cd starveil-server/frontend
npm ci && npm run gate && npm run build   # 先 dist/，再 dist/admin/
sudo rsync -a --delete dist/ /srv/starveil-server/frontend/dist/
```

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

# 端到端冒烟（默认只读）
BASE=http://127.0.0.1:8080 ADMIN_USERNAME=admin ADMIN_PASSWORD='<口令>' \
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
DEPLOY_HOST=root@your.host ./scripts/deploy.sh
```

可选变量：`DEPLOY_DIR`（默认 `/srv/starveil-server`）、`DEPLOY_SERVICE`（默认 `starveil`）、
`DEPLOY_SSH_PORT`（默认 22）、`WITH_ADMIN=0`（上传后移除后台产物）、`ADMIN_USERNAME`、`ADMIN_PASSWORD`（自检用）。

脚本顺序（任何一步失败立即非 0 退出）：

1. 本地交叉编译 `GOOS=linux` 的 `bin/api`、`bin/migrate`、`bin/smoke`；
2. 本地 `npm ci && npm run gate && npm run build` 打前端产物（C 端 + 后台，同一个 dist）；
3. 检查服务器上的 `.env` 存在且权限是 600；
4. 上传二进制 → **先跑 `bin/migrate`**（失败就停，线上仍是老二进制 + 老 schema）；
5. 推送 `frontend/dist` → 切换二进制 → `systemctl restart`；
6. `curl /livez` 与 `curl /readyz`；
7. 冒烟：默认 `SMOKE_SKIP_WRITE=1`（只读，不建账号）。要跑账号链路：

```bash
DEPLOY_HOST=root@your.host SMOKE_WRITE=1 SMOKE_USER=tester SMOKE_PASSWORD='<口令>' ./scripts/deploy.sh
```

冒烟工具跑完即从服务器删除（`bin/smoke` 不留在生产机上）。
注意：迁移已经是"先迁移再重启"，如果迁移成功而重启失败，线上是**新 schema + 老二进制**，
本仓库的迁移只做加法，老二进制仍能工作；修好启动问题再重跑脚本即可。

## 9. CI

两套等价配置，都在**仓库根**（GitHub Actions 只扫根 `.github/workflows/`）：

- `.github/workflows/server.yml`（GitHub Actions）
- `.gitea/workflows/ci.yml`（Gitea Actions；只有仓库托管在 Gitea 时才会被读）

路径过滤都是 `starveil-server/**`，四个 job：`gate`（gofmt + 文件规模 + vet + 单测）、
`race`（`go test -race ./...`）、`lint`（golangci-lint，版本锁在 `v2.14.0`）、
`admin`（`npm ci` + `npm run gate` + `npm run build`）。

lint 刻意不用 `golangci-lint-action`：v6 只认 golangci-lint v1，配 v2 会失败；
workflow 里直接下载锁定版本的二进制，两个平台跑同一条命令。

Gitea 默认**关闭** Actions，需要管理员改 `app.ini` 后重启 Gitea：

```ini
[actions]
ENABLED = true
```

本地等价命令：`make verify`（gate + lint + admin-gate）。

## 10. 单实例前提

**本服务只支持单实例部署**，不要起第二个 `starveil` 进程，也不要做"两个 API + 负载均衡"：

- 定时任务调度器跑在 API 进程里（`internal/schedule/runner.go`），按 `cron_task` 每分钟扫一次，
  用 `last_run_at` 的分钟粒度防重——只能防进程内 ticker 抖动，**挡不住跨进程并发**。
  两个实例会把同一条采集任务各跑一遍，内容重复入库。
- 采集 worker 用 Redis `BRPOP` 抢任务，多实例是安全的；但调度器不是。

要横向扩容，先给 `cron_task` 加行锁（`SELECT ... FOR UPDATE SKIP LOCKED` 领任务）再做。
在那之前，重启/升级只能一台机器上做（`systemctl restart`，不是滚动发布）。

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

写入 `/usr/local/bin/starveil-backup.sh`（`sudo vi` 打开编辑），内容：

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

```bash
sudo chmod 700 /usr/local/bin/starveil-backup.sh
sudo /usr/local/bin/starveil-backup.sh && ls -lh /srv/backup/starveil/daily
```

### 12.2 crontab

```bash
sudo crontab -e
```

```cron
# 每天 03:10 全量备份（含库、uploads、.env），保留策略在脚本里
10 3 * * * /usr/local/bin/starveil-backup.sh >> /var/log/starveil-backup.log 2>&1

# 每周日凌晨 04:20 清理半年前的孤立上传文件（先看输出，再删 -print 后的动作）
20 4 * * 0 find /srv/starveil-server/data/uploads -type f -mtime +180 -print | head -50 >> /var/log/starveil-uploads.log 2>&1
```

> `uploads/` 里的文件删了不可恢复，且可能有库里仍引用的旧头像。上面的任务只**打印**候选清单；
> 确认清单里没有在用的文件后，把 `-print` 换成 `-delete`。不要一上来就删。

### 12.3 恢复演练（每月一次，恢复到一个一次性库）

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
| 后台白屏、控制台 `/assets/*.js` 404 | 产物没用 `base=/admin/` 构建，或 nginx 缺 `/admin/` alias。重新 `npm run build` 并按第 6 节核对 |
| 后台上传图片返回 413 | `/admin/api/` 的 `client_max_body_size` 还是默认 1m |
| `/readyz` 返回 503 | DB 不可连，或 schema 落后（跑 `cmd/migrate`）；响应体 `msg` 是"服务异常"，细节看 `journalctl -u starveil` |
| 重启后立刻又挂 | `.env` 写错被配置校验拒绝，`journalctl` 里会点名具体键（例如 `READ_TIMEOUT 不是合法时长`） |
| 登录后刷新又掉登录 | 反代没传 `X-Forwarded-Proto`，cookie 的 Secure 标志与实际协议不一致 |
