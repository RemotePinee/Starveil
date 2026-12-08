# starveil-server

Starveil 独立后端（Go）。**不依赖 macCMS**：内容、分类、用户、积分、采集、运营后台全部自持。

> **迁移提示**：早期版本的 PHP 苹果 CMS 插件（`server/starveilapi/`）已从仓库删除，
> 不再维护。之前 fork 过旧版的请直接按本 README 与 `docs/deploy.md` 部署独立后端；
> 旧库数据用 `tools/import` 迁移，不要再安装旧插件。

文档与规范：
- `docs/api-endpoints.md`（仓库根）——客户端接口契约
- `docs/deploy.md`（本目录）——部署、CI、备份与恢复
- `docs/go-live.md`（本目录）——上线检查单

## 目录

```
cmd/api/                HTTP 入口：装配 config/logger/DB → 校验 schema → 起服务 → 优雅退出
cmd/migrate/            迁移器：把 migrations/ 里未应用的脚本跑完，幂等
internal/
  collect/              采集任务：Redis 队列 + 消费 worker + 规范化入库
  domain/               纯逻辑：apierr 错误码、account/home/payment/vod 规则
  platform/             config（环境变量+校验）、log、migrate（前向迁移+校验和）、
                        admin（后台鉴权）、cron（cron 表达式）、redisx
  repo/mysql/           MySQL 访问层：连接池 + 各领域查询实现
  schedule/             定时任务调度器（GET_LOCK 选主，多实例安全）
  service/              编排与事务边界
  transport/            响应壳、中间件、v1.<domain>/<action> 分发、后台路由
migrations/             前向迁移，文件名即版本号（0001_*.sql 起，只增不改）
frontend/               前端唯一 package：C 端在 src/，后台在 admin/src/；一次 build 出 dist/ 与 dist/admin/
deploy/                 systemd unit 与 nginx 站点配置示例
scripts/deploy.sh       一键部署：构建 → 同步 → 迁移 → 重启 → 自检
tools/gate/             闸门实现（本地与 CI 同一命令）
tools/smoke/            端到端冒烟（默认只读，覆盖探针与账号链路）
tools/import/           老站数据导入
data/uploads/           用户上传（运行时目录，不入库）
```

## 闸门

```bash
go run ./tools/gate     # 格式 + 文件规模 + vet + 单测
golangci-lint run ./... # 静态检查（CI 也跑，版本锁在 workflow 的 v2.14.0）
go test -race ./...     # 竞态（Linux/CI，Windows 本地缺 cgo）
```

约束与客户端 `AGENTS.md` 同构：单文件目标 400 行，>450 触发判断（拆分或登记
`config/file-size-exemptions.json`）；函数 40 行、参数 5、圈复杂度 10、嵌套 3；
禁片段（硬编码密钥、明文 http、`InsecureSkipVerify`、裸 `fmt.Print*`、请求路径 `panic(`）。

CI 在仓库根：`.github/workflows/server.yml`（唯一真源；过渡期的 `.gitea/workflows/` 已随迁移删除），
路径过滤 `starveil-server/**`，job 为 `gate` / `race` / `lint` / `web-gate` / `web-e2e`。

## 当前状态

| 面 | 现状 |
|---|---|
| 客户端接口 | 101 个注册（`v1.<domain>/<action>`，前缀 `/api/`；含同路径多动词、别名、AI 找片与求片、评论投票、预告片流与埋点，以及 iOS 软件源 `v1.main/iosSource.json` 与 OTA 清单 `v1.main/iosManifest.plist`），未注册 action 回 `9001` + HTTP 404 |
| 弹幕接口 | `v1.danmu`（列表，keyset 分页）与 `v1.danmu/add`（待审 + `client_msg_id` 幂等），统一走 `/api/` 前缀，成功码 `code==200` |
| 后台接口 | 110 个 action（141 个方法，`/admin/api/`），覆盖概览、片库、分类、横版海报、新片预告、专题、直播、弹幕、评论、留言、订单、退款、对账、卡密、用户、积分任务、采集与多源归并、定时任务、运营助手（Agent / 知识库 / 求片榜）、设置、两步验证 |
| 后台前端 | `frontend/admin/`（同一 package 的第二入口）：概览、首页装修（支持 Android / iOS / Web 三端预览）、新片预告、专题、片库、分类、横版海报、直播/分组、消息推送、弹幕库、评论审核、留言审核、订单、退款管理、对账差异、提现审核、卡密、支付渠道、用户、会员组/套餐、积分与任务、播放器、采集/日志/多源归并/源配置、定时任务、版本（Android APK + iOS 软件源/证书站/OTA 三模式分发）、管理员、设置（12 组 91 项）及右上角运营助手浮层（Agent / 知识库 / 求片榜） |
| 数据库 | MySQL，`migrations/` 里 101 个前向迁移（`0001`..`0102`，校验和防改历史） |
| 采集 | Redis 队列 + 消费 worker + 定时任务调度器（GET_LOCK 选主，多实例安全） |
| 鉴权 | 后台会话 cookie（HttpOnly + CSRF 双提交）+ 可选 TOTP；客户端账号会话与设备登录 |
| 支付 | 易支付：验签 → 金额比对 → 主动查单 → 幂等发权益，回调写 `payment_log` |
| 健康检查 | `/livez`（进程存活）、`/readyz`（DB 可 ping + schema 版本一致，不满足 503） |

已知边界（不是待办，是设计取舍）：

- **默认单机部署**：定时任务已用 MySQL `GET_LOCK` 选主，多个 API 不会重复执行；
  但上传文件落本机 `data/uploads`，跨主机扩容需要共享存储/对象存储；
- `/readyz` 不检查 Redis：采集队列不可用只影响采集页，不该摘掉整站流量。

## 本地运行

```bash
ENV=dev ADDR=:8080 go run ./cmd/api
curl -i http://127.0.0.1:8080/livez
curl -i http://127.0.0.1:8080/api/v1.main/startup

# 需要真实数据时：先建库并迁移，再带 DB_DSN 启动
DB_DSN="user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&charset=utf8mb4" go run ./cmd/migrate
DB_DSN="..." ADMIN_PASSWORD='<至少 8 位>' go run ./cmd/api
```

后台开发：`cd frontend && npm ci && npm run dev:admin`（开发地址 `http://localhost:5174/admin/`，
`/api`、`/admin/api` 由 vite 代理到 `127.0.0.1:8080`）。C 端开发是 `npm run dev`（5173）。

## 部署

见 `docs/deploy.md`。配置模板是 `.env.example`（复制成 `.env` 后 `chmod 600`），
一键部署脚本是 `scripts/deploy.sh`，systemd 与 nginx 示例在 `deploy/`。

## 安全基线

- 密钥只从环境变量读取，仓库里不出现口令与 token（`.env` 已被忽略）。
- 日志不记 query（`findpass` 是 GET 带密码，`user_pwd` 会随 query 落盘）。
- 客户端地址只打 host（同客户端 `PlayerLog.hostOf` 规则）。
- 响应统一 `Cache-Control: no-store`，避免登录态/订单被中间层缓存。
