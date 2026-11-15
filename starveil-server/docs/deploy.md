# 部署手册

> 目标：一台装了 Nginx + MySQL 8 的机器，按本文件从零把一个可运营的后端跑起来。

## 1. 依赖

| 组件 | 版本 | 说明 |
|---|---|---|
| Go | 1.26+ | 编译 `cmd/api` 与 `cmd/migrate` |
| MySQL | 8.0+ | 库 `starveil`，utf8mb4 |
| Redis | 7+ | 采集队列（可选；不配则采集页显示"未配置"） |
| Nginx | 1.20+ | 反代 `/icciu_api.php/`、`/admin/`、`/uploads/` |

## 2. 配置

全部走环境变量，**不要写进代码或仓库**：

```bash
# 必填
DB_DSN="user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4"
ADMIN_USERNAME="admin"        # 首次引导创建的管理员账号名
ADMIN_PASSWORD="<初始口令，至少 8 位；只在库里没有账号时用于建号>"
ADDR="127.0.0.1:8080"          # 交给 Nginx 反代，不要直接暴露公网
ENV="prod"

# 支付（易支付）
EPAY_PID="1001"
EPAY_KEY="<商户密钥>"
EPAY_API="https://pay.example.com"
EPAY_NOTIFY_URL="https://your.domain/icciu_api.php/v1.Payment/notify"
EPAY_RETURN_URL="https://your.domain/icciu_api.php/v1.Payment/return"
EPAY_SITENAME="Starveil"

# 采集队列（可选）
REDIS_ADDR="127.0.0.1:6379"
```

后台可改的配置（短信网关、SSV 密钥、CDN 域名与密钥等）在**后台 → 站点设置**里填，
不要塞进环境变量——那些是运营要随时改的。

## 3. 建库与迁移

```bash
mysql -uroot -p -e "CREATE DATABASE starveil DEFAULT CHARSET utf8mb4;"
cd starveil-server
DB_DSN="..." go run ./cmd/migrate      # 幂等，重复跑只应用未执行的文件
```

迁移文件在 `migrations/`，编号连续；**不要手改已上线文件**，要改就加新文件。

## 4. 构建与运行

```bash
cd starveil-server
go build -trimpath -o bin/api ./cmd/api

# systemd
cat >/etc/systemd/system/starveil.service <<'EOF'
[Unit]
Description=Starveil API
After=network.target mysql.service redis.service

[Service]
User=www-data
WorkingDirectory=/srv/starveil-server
EnvironmentFile=/srv/starveil-server/.env
ExecStart=/srv/starveil-server/bin/api
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload && systemctl enable --now starveil
```

上传目录是相对 `WorkingDirectory` 的 `data/uploads`，需要 `www-data` 可写：

```bash
mkdir -p /srv/starveil-server/data/uploads && chown -R www-data:www-data /srv/starveil-server/data
```

## 5. Nginx

```nginx
server {
    listen 443 ssl http2;
    server_name your.domain;

    # 客户端接口：路径前缀由客户端写死，必须原样反代
    location /icciu_api.php/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_read_timeout 30s;
        client_max_body_size 4m;   # 头像/二维码上传
    }

    # 后台接口
    location /admin/api/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }

    # 上传文件
    location /upload/  { alias /srv/starveil-server/data/uploads/; }
    location /uploads/ { alias /srv/starveil-server/data/uploads/; }

    # 后台前端（构建产物）
    location /admin/ {
        alias /srv/starveil-admin/;
        try_files $uri $uri/ /admin/index.html;
    }
}
```

后台前端构建：

```bash
cd starveil-server/admin
npm ci && npm run gate && npm run build
rsync -a dist/ /srv/starveil-admin/
```

## 6. 上线自检

```bash
# 健康检查
curl -fsS http://127.0.0.1:8080/livez
curl -fsS http://127.0.0.1:8080/readyz

# 端到端冒烟（25 项，含后台与账号链路）
BASE=https://your.domain ADMIN_PASSWORD="<口令>" go run ./tools/smoke
```

`tools/smoke` 会注册一个 `smoke_xxxxxx` 账号；生产环境可加 `SMOKE_SKIP_WRITE=1` 只跑只读项。

## 6.5 一键部署与 CI

### 一键部署

```bash
DEPLOY_HOST=root@your.host DEPLOY_DIR=/srv/starveil ADMIN_PASSWORD='<后台口令>'   ./scripts/deploy.sh
```

脚本做的事：本地 `go build` + `npm run gate && npm run build` → scp 后端二进制 →
tar 推送 `admin/dist` → `systemctl restart` → 请求 `/livez` → 跑 `tools/smoke`。
任何一步失败立即非 0 退出，不会留下"重启了但起不来"的中间态。

### CI

仓库里有两套等价配置：

- `.github/workflows/go.yml`（GitHub Actions）
- `.gitea/workflows/ci.yml`（Gitea Actions）

Gitea 默认**关闭** Actions，需要管理员在服务器上改 `app.ini`：

```ini
[actions]
ENABLED = true
```

重启 Gitea 后，在仓库设置里就能看到 Actions；推送到 `main` 会自动跑
`go run ./tools/gate`、`golangci-lint`、后台 `npm run gate` 三个任务。

本地等价命令：`make verify`（gate + lint + admin-gate）。

## 7. 支付回调

1. 易支付后台把异步通知地址填成 `EPAY_NOTIFY_URL`；
2. 本服务处理回调时的顺序是：解析白名单 → 验签 → 金额比对（本地 `order.amount_cents`）
   → **主动查单** → 幂等更新 → 发权益；任一步失败回 `fail`；
3. 每条回调都写 `payment_log`，出问题先查这张表。

## 8. 备份

最少要备三样：MySQL `starveil`、`data/uploads`、后台账号口令（`ADMIN_PASSWORD`）。
采集源/任务历史在库内 `collect_source`、`collect_job`，跟库一起备份即可。
