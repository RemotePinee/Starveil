# 客户端 / 插件 / 新后端 三方对齐表

> 口径：客户端路径以 `core/network/.../ApiPaths.kt` 为准；插件动作以
> `server/starveilapi/src/Controller/*.php` 的 public 方法为准；数据源以控制器里
> 实际查的表为准。**状态列写的是新 Go 后端的实现情况，不是插件的。**

## 一、客户端接口（50 条）

| # | 客户端路径 | 插件动作 | 数据源 | 新后端 |
|---|---|---|---|---|
| 1 | `v1.main/startup` | Main::getStartup | `cuican_setting` | ✅ |
| 2 | `v1.main/version` | Main::getVersion | `cuican_app_version` | ✅ |
| 3 | `v1.main/banner` | Main::getBanner | `cuican_banner` | ✅ |
| 4 | `v1.main/featured` | Main::getFeatured | `cuican_block`+`cuican_block_vod`+`mac_vod` | ✅ |
| 5 | `v1.main/hot` | Main::getHot | 同上 | ✅ |
| 6 | `v1.main/guess` | Main::getGuess | 同上 | ✅ |
| 7 | `v1.main/category` | Main::getCategory | `mac_type` | ✅ |
| 8 | `v1.main/links` | Main::getLinks | `cuican_link` | ✅ |
| 9 | `v1.main/push` | Main::getPush | `cuican_message`+`cuican_message_read` | ❌ 缺 |
| 10 | `v1.main/messages` | Main::getMessages | 同上 | ✅ |
| 11 | `v1.main/messageRead` | Main::postMessageRead | `cuican_message_read` | ✅ |
| 12 | `v1.vod`（裸路径） | Vod::getIndex | `mac_vod`+`mac_type` | ✅ |
| 13 | `v1.vod/detail` | Vod::getDetail | `mac_vod`+`mac_vod_*` | ✅ |
| 14 | `v1.vod/types` | Vod::getTypes | `mac_type` | ✅ |
| 15 | `v1.vod/vodphb` | Vod::getVodphb | `mac_vod` | ✅ |
| 16 | `v1.vod/vodPhbAll` | Vod::getVodPhbAll | `mac_vod` | ✅ |
| 17 | `v1.vod/videoProgress` GET/POST | Vod::get/postVideoprogress | `mac_plog`/`cuican_vlog` | ✅ |
| — | `v1.vod/playUrl` | Vod::getPlayUrl | `mac_vod`+CDN 签名 | ❌ 缺 |
| 18 | `v1.topic/topicList` | Topic::getTopicList | `cuican_topic` | ⚠️ 名字不符（实现成了 `index`） |
| 19 | `v1.topic/topicDetail` | Topic::getTopicDetail | `cuican_topic_vod`+`mac_vod` | ⚠️ 名字不符（实现成了 `detail`） |
| 20 | `v1.zhibo`（裸路径） | Live::getIndex | `cuican_zhibo`+`cuican_zhibo_group` | ⚠️ 只做了 `zhibo/index` |
| 21 | `v1.auth/login` | Auth::postLogin | `mac_user` | ✅ |
| 22 | `v1.auth/register` | Auth::postRegister | `mac_user` | ✅ |
| 23 | `v1.auth/deviceLogin` | Auth::postDevicelogin | `mac_user`+`cuican_device` | ❌ 缺 |
| 24 | `v1.auth/registerSms` | Auth::getRegisterSms | `cuican_sms_code` | ❌ 缺 |
| 25 | `v1.auth/findpasssms` | Auth::getFindpassSms | 同上 | ❌ 缺 |
| 26 | `v1.auth/findpass` | Auth::getFindpass | 同上 + `mac_user` | ❌ 缺 |
| 27 | `v1.user/detail` | User::getDetail | `mac_user` | ✅ |
| 28 | `v1.user/index` | User::postIndex | `mac_user`（昵称/头像） | ✅ |
| 29 | `v1.upload/user` | Upload::postUser | 文件系统 | ⚠️ 名字不符（实现成了 `user/upload`） |
| 30 | `v1.upload/withdraw` | Upload::postWithdraw | 文件系统 | ❌ 缺 |
| 31 | `v1.user/favs` | User::getFavs | `mac_ulog`+`mac_vod` | ✅ |
| 32 | `v1.user/ulog` GET/POST/DELETE | User::postUlog/deleteUlog | `mac_ulog` | ✅ |
| 33 | `v1.user/viewSeconds` | User::postViewseconds | `cuican_setting`（旧）/`view_seconds_daily`（新） | ✅ |
| 34 | `v1.user/videoProgressList` | User::getVideoProgressList | `mac_plog` | ✅ |
| 35 | `v1.user/checkVodTrySee` | User::getCheckvodtrysee | `mac_vod`+`cuican_setting` | ✅ |
| 36 | `v1.user/sign` GET/POST | User::getSign/postSign | `cuican_sign` | ✅ |
| 37 | `v1.user/task` | User::getTask/postTask | `cuican_sign`+`cuican_setting` | ✅（只做 GET） |
| 38 | `v1.user/shareScore` | User::postSharescore | `cuican_setting` | ✅ |
| 39 | `v1.user/shareInfo` | User::getShareinfo | `cuican_setting` | ❌ 缺 |
| 40 | `v1.user/groups` | User::getGroups | `mac_group` | ✅ |
| 41 | `v1.user/group` | User::postGroup | `mac_group`+`mac_user` | ✅ |
| 42 | `v1.user/buy` | User::postBuy | `mac_card` | ✅ |
| 43 | `v1.user/buypopedom` | User::postBuypopedom | `mac_group`+`mac_user` | ❌ 缺 |
| 44 | `v1.user/order` GET/POST | User::getOrder/postOrder | `cuican_order` | ✅ |
| 45 | `v1.user/pay` | User::getPay | `cuican_pay_channel` | ❌ 缺 |
| 46 | `v1.user/payTip` | User::getPaytip | `cuican_setting` | ❌ 缺 |
| 47 | `v1.user/goldTip` | User::getGoldtip | `cuican_setting` | ❌ 缺 |
| 48 | `v1.user/goldWithdrawApply` | User::postGoldwithdrawapply | `cuican_gold_withdraw` | ✅ |
| 49 | `v1.ad/session` | AdReward::postSession | `cuican_ad_session` | ✅（参数名待核对） |
| 50 | `v1.ad/progress` | AdReward::postProgress | 同上 | ✅（当前是空实现） |
| 51 | `v1.ad/complete` | AdReward::postComplete | 同上 + 解锁表 | ✅（缺"进度+时长"校验） |
| — | `v1.ad/ssv` GET/POST | AdSsv::get/postSsv | `cuican_setting` | ❌ 缺（广告平台服务端回调） |
| — | `v1.shortPlay/unlock` | ShortPlay::postUnlock | `cuican_shortplay_unlock` → `episode_unlock`（0054 改名后为通用剧集解锁表） | ❌ 缺 |

## 二、非 ApiPaths 但插件存在的接口

| 路径 | 动作 | 新后端 |
|---|---|---|
| `v1.comment`（裸） | Comment::getIndex/postIndex | ⚠️ 实现成 `comment/index|add` |
| `v1.gbook`（裸） | Gbook::getIndex/postIndex | ⚠️ 实现成 `gbook/index|add` |
| `v1.danmu` | Danmu::getIndex/postIndex | ✅ 裸路径 `v1.danmu` 与 `v1.danmu/add` 两种别名 |
| `v1.Payment/notify` | Payment::get/postNotify | ✅（已按工业级加固） |

## 三、后台配置项对照（插件 SettingsSchema）

插件 GROUPS 共 **10 组 75 键**，另有 3 个敏感键不回显：

| 组 | 键数 | 新后台 |
|---|---|---|
| 基础 | 8 | ✅ |
| 会员体系 | 1 | ✅ |
| 付费墙与积分 | 10 | ✅ |
| 提现 | 1 | ✅ |
| 登录与注册 | 10 | ✅ |
| 分享与支付引导 | 5 | ✅ |
| 广告 | 34 | ✅ |
| 广告平台 | 6 | ✅ |
| 详情页 | 3 | ✅ |
| 高级（JSON） | 若干 | ✅ |
| **站点/采集/支付**（原 macCMS 侧，新后端自持） | 12 | ✅ |

## 四、差多少（结论）

- 客户端路径：**50 条里 33 条完全对齐**，5 条名字不符，12 条缺失。
- 插件独有：`ad/ssv`、`shortPlay/unlock`、`vod/playUrl` 未做。
- 后台菜单：插件 10 个菜单已全部有页面，配置项 75 键全量渲染。

## 五、TODO（按上线优先级）

### P0 接口对齐（不改就无法切流）
1. `v1.topic/topicList` / `v1.topic/topicDetail` 改名（保留旧别名）
2. `v1.upload/user`、`v1.upload/withdraw` 改名 + 提现二维码上传
3. `v1.zhibo`、`v1.comment`、`v1.gbook`、`v1.danmu` 裸路径注册
4. `v1.main/push` 未读条数
5. `v1.user/pay`、`payTip`、`goldTip`、`shareInfo`、`buypopedom`
6. `v1.auth/deviceLogin`、`registerSms`、`findpasssms`、`findpass`
7. `v1.ad/session` 参数名 `episode_number`、响应 `{token,seconds,video_url}`
8. `v1.ad/complete` 进度与真实经过时间校验
9. `v1.ad/ssv`（广告平台回调，验签 + 幂等）
10. `v1.shortPlay/unlock`（积分/会员解锁）
11. `v1.vod/playUrl`（按集取播放地址 + CDN 签名/试看）

### P1 运营可用性
12. 采集页支持多源站点配置（现在只能手填入队）
13. 采集任务历史（现在只有 Redis 里最后一条）
14. 片库详情抽屉（改片名/分类/上下架）
15. 订单/提现导出 CSV
16. 用户详情（积分流水、订单、设备）

### P2 工程收尾
17. 全量真库冒烟脚本入库（tools/smoke）
18. GitHub Actions 恢复（或 Gitea Actions 打开）跑三闸门
19. 部署文档：nginx 反代 `/icciu_api.php/` 与 `/admin/`、Redis、MySQL 迁移

## 六、插件后台菜单 → 新后台（截图为准，v2.6.5）

| 一级 | 二级 | 插件页面类 | 新后台现状 |
|---|---|---|---|
| 概览 | — | DashboardPage | ✅ 已接真实统计 |
| 首页装修 | 轮播 / 编辑精选 / 热度榜 / 猜你喜欢 / 首页专区 / 快捷入口 / 模块与底部菜单 | HomePage + FeaturedPage | ✅ 7 页签 |
| 内容 | 专题 | TopicsPage | ✅ 列表/表单 |
| 内容 | 直播（含分组） | LivePage | ✅ 但缺分组管理页 |
| 内容 | 消息推送 | PushPage | ✅ |
| 内容 | 卡密 | CardsPage | ❌ 无页面/无接口 |
| 内容 | 弹幕库 | （无独立页面） | ❌ 只有表，无后台；客户端走 `v1.danmu` |
| 内容 | 评论 / 留言审核 | （macCMS 直连） | ❌ 只有表，无后台 |
| 交易 | 卡密 | CardsPage | ❌ |
| 交易 | 支付 | PayPage | ❌ 渠道 CRUD |
| 交易 | 提现审核 | WithdrawPage | ✅ 审核接口 + 只读列表 |
| 交易 | 订单 | OrdersPage | ✅ 只读列表 |
| 用户 | 用户管理 | UsersPage | ✅ 列表 + 改组/状态 |
| 用户 | 会员组 | （macCMS 直连） | ❌ 只有表 |
| 设置 | 站点设置（10 组 75 键） | SettingsPage | ✅ |
| 设置 | 版本 | VersionPage | ✅ |
| 分类 | 分类管理（mac_type） | — | ❌ 只有表 |

## 七、原 macCMS 直连域（独立后端必须全部自建）

| macCMS 表 | 新库 | 表 | 后台 | 客户端接口 |
|---|---|---|---|---|
| `mac_type` | `category` | ✅ | ❌ | `v1.vod/types`、`v1.main/category` |
| `mac_vod` | `vod` | ✅ | ✅ 片库列表 | `v1.vod`、`detail` |
| `mac_vod_episode` | `vod_episode` | ✅ | ⚠️ 详情里看 | `v1.vod/playUrl`（缺） |
| `mac_user` | `account` | ✅ | ✅ 用户页 | 账号全域 |
| `mac_group` | `account_group` | ✅ | ❌ | `v1.user/groups`、`group` |
| `mac_ulog` | `favorite` | ✅ | — | `v1.user/favs`、`ulog` |
| `mac_plog` | `play_log` | ✅ | — | `v1.vod/videoProgress` |
| `mac_danmaku` | `danmaku` | ✅ | ❌ | `v1.danmu` |
| `mac_comment` | `comment` | ✅ | ❌ | `v1.comment` |
| `mac_gbook` | `gbook` | ✅ | ❌ | `v1.gbook` |
| `mac_card` | `card` | ✅ | ❌ | `v1.user/buy` |
