# 上线检查单

> 用途：把「能不能上」从感觉变成可勾选的清单。每条都能用命令或页面验证。
> 状态口径：✅ 已具备 · ⚠️ 需要你决策或外部条件 · ❌ 未做

## 一、接口面

| 项 | 状态 | 怎么验 |
|---|---|---|
| 客户端 61 个路径常量全部有实现 | ✅ | `comm -23` 比对 `ApiPaths.kt` 与路由表，结果为空 |
| 启动配置字段名与 `StartupDto` 一致 | ✅ | `v1.main/startup` 返回 `force_login`/`member_enabled`/`payments`；`TestStartupMapsToClientContract` |
| 弹幕走 `v1.danmu`（不再有 CMS 兼容壳） | ✅ | `code==200`，`data.{total,list}` 与客户端 `DanmuDto` 对齐；参数非法 400、未登录 401、频控 429、`client_msg_id` 幂等 |
| 支付回调 | ✅（协议层） | 验签 → 金额 → **主动查单** → 幂等 → 发权益；4 个流程测试 |
| 订单查询接口已开通（`api.php?act=order`） | ⚠️ **必须人工确认** | 拿一个**不存在的单号**查一次，返回结构正确的 JSON（`code:1` + `data`）才算开通；返回 HTML/404、或 `code:0` 说明定制版没开——此时回调会被一律判 `reject:query-failed`（用户付了钱拿不到权益），日对账也一条都跑不动 |
| 单日超过 2000 单的日对账能续跑 | ✅ | 调度器在 `remaining=true` 时不写"已核完"标记，下一分钟带游标继续；`TestDailyReconcileKeepsGoingWhenTruncated`、`TestDailyReconcileReportsRemainingWhenTruncated` |
| 服务端定价（不接受客户端金额） | ✅ | `POST v1.user/order` 只认 `plan_id`：金额/天数/会员组全取 `member_plan`（published），客户端 `price` 不符回 409；`TestCreateOrderPricesFromServerPlan` |
| 订单超时关单 | ✅ | 调度器每分钟关 30 分钟前的 `pending` 单；`TestCloseExpiredOrdersSQLOnlyTouchesPending`、`TestSettleSkipRefusesClosed` |
| 回调丢失兜底（主动查单 reconcile） | ✅ | 调度器每分钟查一次 2 分钟～7 天前的 `pending` 单，平台已支付则按回调同路径结算，审计写 `accept:reconcile`；`TestReconcileSettlesPaidOrder`、`TestReconcileWindowExcludesFreshOrders` |
| 支付真实商户联调 | ⚠️ | 需要易支付 pid/key，见第四节 |

## 二、数据与迁移

| 项 | 状态 | 说明 |
|---|---|---|
| 表结构与迁移脚本一致 | ✅ | `schema_migrations` 校验通过；`danmaku` 14 列、`task`/`task_log`、`account_group` 22 列、`card` 双金额 |
| 迁移可重复执行 | ✅ | `cmd/migrate` 按版本记录，已执行文件不会重跑 |
| 老数据迁移 | ❌（你已明确暂不做） | `tools/import` 目前只覆盖分类 + 影片 + 剧集 |
| 快照/缓存失效 | ✅ | 无本地快照，接口直连库 |

## 三、后台

| 页面 | 状态 |
|---|---|
| 概览（真实统计 + 入库趋势 + 队列状态） | ✅ |
| 首页装修（Android / iOS / Web 三端预览 + 7 页签 + 新片预告 + 横版海报） | ✅ |
| 片库 / 分类 / 专题 / 直播 / 直播分组 / 多源归并 | ✅ |
| 消息推送 / 版本（Android APK + iOS 软件源 / 证书站 / OTA） | ✅ |
| 弹幕库 / 评论审核 / 留言审核 | ✅ |
| 订单 / 退款管理 / 对账差异 / 提现审核 / 卡密（生成·停售·导出）/ 支付渠道 | ✅ |
| 用户（详情：积分流水/订单/设备）/ 会员组 / 积分与任务 | ✅ |
| 采集（选源·入队·历史）/ 采集源 / 定时任务 | ✅ |
| 设置（12 组 91 项） | ✅ |
| 运营助手浮层（Agent · 知识库 · 求片榜） | ✅ |

## 四、需要你提供或拍板

1. **易支付商户号**：`EPAY_PID` / `EPAY_KEY` / `EPAY_API`。
   拿到后跑一次真实小额下单，确认回调落库、权益到账、`payment_log` 有 `accept` 记录。
2. **CI 开关**：`.github/workflows/server.yml` 已就绪；Gitea 侧若不开 Actions，
   合并前需在本地跑 `go run ./tools/gate`。开启方式见 `deploy.md`。
3. **广告 SSV 密钥**：`ad_ssv_secret` 在后台设置页填，广告平台侧回调地址填
   `https://<域名>/api/v1.ad/ssv`。

## 五、部署动作（按顺序）

```bash
# 1. 库
mysql -uroot -p -e "CREATE DATABASE starveil DEFAULT CHARSET utf8mb4;"
DB_DSN="..." go run ./cmd/migrate

# 2. 配置（见 deploy.md 第 3 节：.env + chmod 600）
#    至少要有 DB_DSN / ADMIN_PASSWORD / EPAY_*，Redis 可选

# 3. 发布（迁移由脚本在重启前自动执行；冒烟默认只读）
DEPLOY_HOST=root@your.host bash scripts/deploy.sh

# 4. 自检
BASE=https://your.domain ADMIN_USERNAME=admin ADMIN_PASSWORD='<口令>' \
  SMOKE_SKIP_WRITE=1 go run ./tools/smoke
```

## 六、回滚

- 代码：`git revert <commit>` 后重跑 `scripts/deploy.sh`
- 数据：迁移只增不改列名（除 0011 的 `danmaku` 重建），回滚代码不会让旧库报错；
  如需回滚 0011，先 `mysqldump starveil danmaku` 备份再用旧结构重建

## 七、上线后 24 小时要看的三件事

1. `payment_log` 里有没有 `reject:*` —— 出现大量 reject 说明回调配置或商户密钥不对
2. `collect_job` 的失败率 —— 定时采集是否在正常跑
3. `admin_audit` 有没有异常登录 —— 后台口令是否泄露
