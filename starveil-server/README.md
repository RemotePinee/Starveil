# starveil-server

Starveil 独立后端（Go）。**不依赖 macCMS**：内容、分类、用户、积分、采集、运营后台全部自持。

规划与规则见：
- `docs/api-endpoints.md`（仓库根）——客户端 61 个接口的完整契约
- `docs/server-plan.md`（仓库根）——依赖审计、采集协议、技术栈、分期计划

## 目录

```
api/                 OpenAPI 契约与生成物（M0 产出）
cmd/api/             HTTP 入口（只做装配）
cmd/worker/          采集与定时任务（M3）
internal/
  domain/            纯逻辑：取不到数据库、HTTP、时间（时间从 clock 注入）
  repo/              sqlc 生成 + 手写 SQL（SQL 只出现在 .sql）
  service/           编排与事务边界
  transport/         响应壳、中间件、v1.<domain>/<action> 分发
  platform/          config / log / 后续 cache、storage、sms、pay
migrations/          goose，只前向
tools/gate/          闸门实现（本地与 CI 同一命令）
```

## 闸门

```bash
go run ./tools/gate     # 格式 + 文件规模 + vet + 单测
golangci-lint run ./... # 静态检查（CI 也跑）
go test -race ./...     # 竞态（Linux/CI，Windows 本地缺 cgo）
```

约束与客户端 `AGENTS.md` 同构：单文件 450 行硬上限、函数 40 行、参数 5、圈复杂度 10、嵌套 3；
禁片段（硬编码密钥、明文 http、`InsecureSkipVerify`、裸 `fmt.Print*`、请求路径 `panic(`）在 review 与后续 `tools/gate` 里逐步补齐。

## 当前状态（M0）

已完成：
- 配置加载与校验（prod 缺 `DB_DSN` 拒绝启动，超时与体积上限有边界）
- 结构化日志（唯一出口，压 host 脱敏工具函数）
- 响应壳 `{code,msg,data}` 与错误码表（码值是契约，只增不改）
- `v1.<domain>/<action>` 分发：未注册 action 回 `9001` + HTTP 404
- 中间件：请求 id、访问日志（只记 path，不记 query）、panic 兜底、安全响应头、体积上限、请求超时
- 健康检查 `/livez`、`/readyz`
- 闸门与 CI

未开始：MySQL/sqlc、鉴权与 cookie 兼容、业务 handler、采集 worker、后台。

## 本地运行

```bash
ENV=dev ADDR=:8080 go run ./cmd/api
curl -i http://127.0.0.1:8080/livez
curl -i http://127.0.0.1:8080/icciu_api.php/v1.main/startup   # 未注册 → 9001
```

## 安全基线

- 密钥只从环境变量读取，仓库里不出现口令与 token。
- 日志不记 query（`findpass` 是 GET 带密码，`user_pwd` 会随 query 落盘）。
- 客户端地址只打 host（同客户端 `PlayerLog.hostOf` 规则）。
- 响应统一 `Cache-Control: no-store`，避免登录态/订单被中间层缓存。
