# 客户端路径 → 新后端 handler 对齐表

> 口径：客户端路径以 `core/network/.../ApiPaths.kt` 为准；handler 以
> `internal/transport/handlers/*.go` 里 `d.Handle` 的注册与函数名为准；数据表以
> handler 最终读写的表为准（`h.xxx` 指 `*Account` / `*Vod` 等 handler 结构体上的方法）。
> 状态列写的是 Go 后端当前的实现情况。
> 历史 PHP 插件已下线，契约以 Go handler 为准；本表最后按代码核对：2026-11-18。

## 一、客户端接口（50 条）

| 客户端路径 | 新后端 handler | 数据表 | 状态 |
|---|---|---|---|
| `v1.main/startup` | `h.startup` | `setting` | ✅ |
| `v1.main/version` | `h.version` | `app_version` | ✅ |
| `v1.main/banner` | `h.banner` | `banner` | ✅ |
| `v1.main/featured` | `h.spotlight(home.SlotFeatured)` | `home_block`+`home_block_vod`+`vod` | ✅ |
| `v1.main/hot` | `h.spotlight(home.SlotHot)` | 同上 | ✅ |
| `v1.main/guess` | `h.spotlight(home.SlotGuess)` | 同上 | ✅ |
| `v1.main/category` | `h.category` | `category` | ✅ |
| `v1.main/links` | `h.links` | `home_link` | ✅ |
| `v1.main/push` | `h.push` | `message`+`message_read` | ✅ 未读条数 `{count}` |
| `v1.main/messages` | `h.messages` | 同上 | ✅ |
| `v1.main/messageRead` | `h.messageRead` | `message_read` | ✅ |
| `v1.vod`（裸路径） | `h.list` | `vod`+`category` | ✅ |
| `v1.vod/detail` | `h.detail` | `vod`+`vod_episode`+`episode_unlock` | ✅ 每集按付费墙决定地址（会员/解锁/试看/空） |
| `v1.vod/types` | `h.types` | `category` | ✅ |
| `v1.vod/vodphb` | `h.rank` | `vod` | ✅ |
| `v1.vod/vodPhbAll` | `h.rankAll` | `vod` | ✅ |
| `v1.vod/videoProgress` GET/POST | `h.progress` / `h.saveProgress` | `play_log` | ✅ |
| `v1.vod/playUrl` | `h.playURL` | `vod`+`episode_unlock`+CDN 签名 | ✅（客户端尚未切过去，详情接口已自带付费墙） |
| `v1.topic/topicList` | `h.topics` | `topic` | ✅ `topicList` 与旧名 `index` 都注册 |
| `v1.topic/topicDetail` | `h.topicDetail` | `topic_vod`+`vod` | ✅ `topicDetail` 与旧名 `detail` 都注册 |
| `v1.zhibo`（裸路径） | `h.lives` | `live`+`live_group` | ✅ 裸路径 + `zhibo/index` + `zhibo/group` |
| `v1.auth/login` | `h.login` | `account` | ✅ |
| `v1.auth/register` | `h.register` | `account` | ✅ |
| `v1.auth/deviceLogin` | `h.deviceLogin` | `account`+`device` | ✅ |
| `v1.auth/registerSms` | `h.registerSms` | `sms_code` | ✅ |
| `v1.auth/findpasssms` | `h.findpassSms` | 同上 | ✅ |
| `v1.auth/findpass` | `h.findpass` | 同上 + `account` | ✅ |
| `v1.user/detail` | `h.detail` | `account` | ✅ |
| `v1.user/index` | `h.updateIndex` | `account`（昵称/头像） | ✅ |
| `v1.upload/user` | `h.uploadAvatar` | 文件系统 | ✅ `upload/user` 与 `user/upload` 两个别名都在 |
| `v1.upload/withdraw` | `h.uploadWithdraw` | 文件系统 | ✅ 落 `/upload/withdraw/`，返回 `data.file` |
| `v1.user/favs` | `h.favs` | `favorite`+`vod` | ✅ |
| `v1.user/ulog` POST/DELETE | `h.addUlog` / `h.removeUlog` | `favorite` | ✅ 增删都在；列表走 `v1.user/favs` |
| `v1.user/viewSeconds` | `h.viewSeconds` | `view_seconds_daily` | ✅ |
| `v1.user/videoProgressList` | `h.progressList` | `play_log` | ✅ |
| `v1.user/checkVodTrySee` | `h.trySee` | `vod`+`setting` | ✅ |
| `v1.user/sign` GET/POST | `h.signState` / `h.sign` | `sign_in` | ✅ |
| `v1.user/task` | `h.task` | `task`+`task_log`+`setting` | ✅ 列表 GET、领取 POST |
| `v1.user/shareScore` | `h.shareScore` | `setting` | ✅ |
| `v1.user/shareInfo` | `h.shareInfo` | `setting` | ✅ `{share_url}` |
| `v1.user/groups` | `h.groups` | `account_group`+`member_plan` | ✅ |
| `v1.user/redeemPlan` | `h.redeemPlan` | `member_plan`+`account_group`+`account` | ✅ 旧名 `v1.user/group` 的别名已删除 |
| `v1.user/buy` | `h.redeemCard` | `card` | ✅ |
| `v1.user/buypopedom` | — | — | ❌ 缺 |
| `v1.user/order` GET/POST | `h.createOrder` / `h.orderDetail` | `order`+`member_plan` | ✅ 下单与查单同路径不同动词 |
| `v1.user/pay` | `h.payInfo` | `pay_channel`+`order` | ✅ **302 跳易支付收银台，不是 JSON**（金额/渠道取自库里的订单） |
| `v1.user/payTip` | `h.payTip` | `setting` | ✅ |
| `v1.user/goldTip` | `h.goldTip` | `setting` | ✅ |
| `v1.user/goldWithdrawApply` | `h.applyWithdraw` | `withdraw` | ✅ |
| `v1.ad/session` | `h.adSession` | `ad_session` | ✅（参数名待核对） |
| `v1.ad/progress` | `h.adProgress` | 同上 | ✅（当前是空实现） |
| `v1.ad/complete` | `h.adComplete` | 同上 + `episode_unlock` | ✅（缺"进度+时长"校验） |
| `v1.ad/ssv` GET/POST | `h.adSsvGet` / `h.adSsvPost` | `setting`+`ad_session` | ✅ 验签用 `ad_ssv_secret`，两种动词都接 |
| `v1.shortPlay/unlock` | `h.unlockEpisode` | `episode_unlock` | ✅ 积分/会员解锁；单价没配回"单集购买暂未开放" |

## 二、不在 ApiPaths 里的接口

这几条客户端没有列在 `ApiPaths.kt`，但裸路径与别名都注册了，改路由前先看这里。

| 客户端路径 | 新后端 handler | 数据表 | 状态 |
|---|---|---|---|
| `v1.comment`（裸） | `h.comments` / `h.addComment` | `comment` | ✅ 裸路径 + `comment/index`、`comment/add` 都在 |
| `v1.gbook`（裸） | `h.gbook` / `h.addGbook` | `gbook` | ✅ 裸路径 + `gbook/index`、`gbook/add` 都在 |
| `v1.danmu` | `h.danmaku` / `h.addDanmaku` | `danmaku` | ✅ 裸路径 `v1.danmu` 与 `v1.danmu/add` 两种别名 |
| `v1.Payment/notify` | `h.notify` | `order`+`payment_log` | ✅（已按工业级加固） |

## 三、差多少（结论）

- 客户端路径：**只剩 `v1.user/buypopedom` 一条没有实现**，其余全部有实现（含别名与裸路径）。
- 不在 ApiPaths 里的三条（`ad/ssv`、`shortPlay/unlock`、`vod/playUrl`）均已实现；
  其中 `vod/playUrl` 客户端还没切过去。
- 后台配置项：`setting` 表的键覆盖了全部 10 组 / 75 项站点配置，配置页全量渲染。

## 四、TODO（按上线优先级）

### P0 接口对齐（不改就无法切流）
1. `v1.user/buypopedom`（会员组购买）
2. `v1.ad/session` 参数名 `episode_number`、响应 `{token,seconds,video_url}` 核对（已实现，契约未对齐）
3. `v1.ad/complete` 补"播放进度 + 真实经过时间"校验（现在只校验参数齐全）

### P1 运营可用性
4. 采集页支持多源站点配置（现在只能手填入队）
5. 采集任务历史（现在只有 Redis 里最后一条）
6. 片库详情抽屉（改片名/分类/上下架）
7. 订单/提现导出 CSV
8. 用户详情（积分流水、订单、设备）

### P2 工程收尾
9. 全量真库冒烟脚本入库（tools/smoke）
10. GitHub Actions 恢复（或 Gitea Actions 打开）跑三闸门
11. 部署文档：nginx 反代 `/icciu_api.php/` 与 `/admin/`、Redis、MySQL 迁移

## 五、历史表名对照（排障用）

旧库的表名在日志、备份、老运维的脑内都还在用；下面只做"这个名字现在叫 `xxx`"的索引，
**契约与口径以第一节的 Go handler 为准**。

| 旧表 | 现表 | 客户端接口 |
|---|---|---|
| `mac_type` | `category` | `v1.vod/types`、`v1.main/category` |
| `mac_vod` | `vod` | `v1.vod`、`v1.vod/detail`、`v1.vod/vodphb` |
| `mac_vod_episode` | `vod_episode` | `v1.vod/detail`（付费墙）、`v1.vod/playUrl` |
| `mac_user` | `account` | 账号全域 |
| `mac_group` | `account_group` | `v1.user/groups`、`v1.user/redeemPlan` |
| `mac_ulog` | `favorite` | `v1.user/favs`、`v1.user/ulog` |
| `mac_plog` | `play_log` | `v1.vod/videoProgress`、`v1.user/videoProgressList` |
| `mac_danmaku` | `danmaku` | `v1.danmu` |
| `mac_comment` | `comment` | `v1.comment` |
| `mac_gbook` | `gbook` | `v1.gbook` |
| `mac_card` | `card` | `v1.user/buy` |
| `cuican_setting` | `setting` | `v1.main/startup`、各 `*Tip` |
| `cuican_banner` | `banner` | `v1.main/banner` |
| `cuican_block` / `cuican_block_vod` | `home_block` / `home_block_vod` | `v1.main/featured|hot|guess` |
| `cuican_link` | `home_link` | `v1.main/links` |
| `cuican_message` / `cuican_message_read` | `message` / `message_read` | `v1.main/push|messages|messageRead` |
| `cuican_topic` / `cuican_topic_vod` | `topic` / `topic_vod` | `v1.topic/topicList|topicDetail` |
| `cuican_zhibo` / `cuican_zhibo_group` | `live` / `live_group` | `v1.zhibo` |
| `cuican_sign` | `sign_in` | `v1.user/sign` |
| `cuican_gold_withdraw` | `withdraw` | `v1.user/goldWithdrawApply` |
| `cuican_ad_session` | `ad_session` | `v1.ad/session|progress|complete|ssv` |
| `cuican_order` | `order` | `v1.user/order`、`v1.user/pay` |
| `cuican_pay_channel` | `pay_channel` | `v1.user/pay` |
| `cuican_app_version` | `app_version` | `v1.main/version` |
| `cuican_sms_code` | `sms_code` | `v1.auth/*Sms` |
| `cuican_device` | `device` | `v1.auth/deviceLogin` |
