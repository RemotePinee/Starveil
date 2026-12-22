# 客户端接口全量清单（当前契约）

> 来源：`core/network/src/main/kotlin/com/starveil/core/network/` 下 14 个 Retrofit 接口，逐条对过签名。
> 客户端共 **66 个 HTTP 方法、61 个路径常量**（`ApiPaths`）。
> 本文同时收录服务端已注册、客户端尚未接入的 `v1.*` 路由；客户端不改，路径与响应壳不变。

---

## 0. 通用约定

| 项 | 值 |
|---|---|
| 前缀 | `https://{host}/api/`（`ApiPaths.PREFIX`）——弹幕 `v1.danmu` 也在这下面，没有第二套前缀 |
| 路径形态 | `v1.<domain>/<action>`，方法名大小写不敏感，后端按 action 前缀反射分发 `get*/post*/delete*` |
| 响应壳 | `{ code: Int, msg: String, data: T? }`，`code == 200` 为成功；业务码沿用旧值（401 未登录、403 禁登、900x 参数/风控） |
| 签名 | 原生客户端 `/api/v1.*` 请求由 `ApiSignatureInterceptor` 注入 HMAC-SHA256 `apikey`（64 位小写 hex，`HMAC-SHA256(secret, "<keytime>\n<UPPER_METHOD>\n<PATH>")`）与秒级 UTC `keytime`（服务端强制校验 ±300s 窗口，缺失/旧版 MD5/篡改均 403）；同源 Web 浏览器请求由服务端按 Origin/Referer/Sec-Fetch-Site 校验放行；外部回调（`v1.Payment/notify`、`v1.Payment/return`、`v1.user/pay`、`v1.ad/ssv`）与公开分发清单（`v1.main/iosSource.json`、`v1.main/iosManifest.plist`）走显式白名单 |
| 登录态 | Cookie（`Set-Cookie` 7 个），核心是 `user_check = md5(user_random-user_name-user_id-)`；无 Bearer |
| 分页 | `page` 从 1 起；`limit` 各接口上限不同（见备注） |
| 编码 | 表单 `application/x-www-form-urlencoded`；上传 multipart 字段名固定 `file` |

---

## 1. 启动与首页（10）

| 方法 | 路径 | 参数 | 响应 | 后端来源 |
|---|---|---|---|---|
| GET | `v1.main/startup` | – | `StartupDto` | 服务端（分类树来自 `category` 表） |
| GET | `v1.main/site` | – | `SiteDto` | Web/分享页：站点名、URL、Logo、备案、SEO |
| GET | `v1.main/banner` | `type_id` | `HomeBannerListDto` | `banner` |
| GET | `v1.main/category` | `type_id`、`need_vod` | `HomeBlockListDto` | `home_block` + `vod` |
| GET | `v1.main/links` | `type_id` | `HomeLinkListDto` | `home_link` + `vod` |
| GET | `v1.main/featured` | `type_id` | `HomeSpotlightDto`（单对象） | `card` + `vod` |
| GET | `v1.main/hot` | `type_id` | `HomeSpotlightDto` | 同上 |
| GET | `v1.main/guess` | `type_id` | `HomeSpotlightDto` | 同上 |
| GET | `v1.main/trailer` | – | 首页预告片推荐板 | `trailer` + `vod`（Web 端用） |
| GET | `v1.main/push` | – | `HomePushDto` | 需登录；`{count}` 未读数 |

## 2. 影片 / 分类 / 搜索 / 榜单 / 进度（16）

| 方法 | 路径 | 参数 | 响应 | 备注 |
|---|---|---|---|---|
| GET | `v1.vod` | `type`,`page`,`limit`,`class`,`area`,`year`,`lang`,`by`,`type_ids` | `PageDto<VodDto>` | 同时承担列表/筛选/搜索；`type_ids` 是逗号串 |
| GET | `v1.vod`（搜索） | `wd`,`page`,`limit`,`type?` | `PageDto<VodDto>` | 同路由，多 `wd` |
| GET | `v1.vod/detail` | `vod_id`,`rel_limit` | `VodDto` | 含三层播放列表 |
| GET | `v1.vod/types` | – | `VodTypeListDto` | `category` |
| GET | `v1.vod/vodphb` | `order_by`,`type`,`page`,`limit` | `RankBoardDto` | `order_by` 带方向空格；无 total |
| GET | `v1.vod/vodPhbAll` | – | `RankCatalogDto` | `{zhui, list}` 两组 |
| POST | `v1.vod/play` | `vod_id` | `{ok:true}` | 起播上报；榜单热度唯一来源 |
| GET | `v1.vod/playUrl` | `vod_id`,`sid`,`nid` | `PlayInfo` | 按集签名地址 + 试看窗口；`locked`/`try_see_seconds`/`points_price` |
| GET | `v1.vod/trailerUrl` | `vod_id` | 预告片直链 | Web 预告展映 |
| GET | `v1.vod/trailerStream` | `vod_id` | 视频流 | Web 同源预告片代理流 |
| POST | `v1.vod/lineFeedback` | `vod_id`,`sid`,`nid` | `Unit` | 播放线路异常反馈 |
| GET | `v1.vod/videoProgress` | `vod_id` | `VideoProgressDto` | 需登录；未看过回 0 |
| POST | `v1.vod/videoProgress` | `vod_id`,`source_index`,`episode_index`,`progress`,`vod_name`,`vod_pic` | `String` | 落 `play_log` |
| GET | `v1.user/checkVodTrySee` | `id`,`nid`,`mid` | `TrySeeDto` | 试看判定 |
| GET | `v1.user/videoProgressList` | – | `VideoProgressListDto` | 最近 10 条 |
| POST | `v1.user/viewSeconds` | `view_seconds` | `ScoreDto` | **增量**秒数，不是累计 |

## 3. 鉴权 / 用户 / 收藏（17）

| 方法 | 路径 | 参数 | 响应 | 备注 |
|---|---|---|---|---|
| POST | `v1.auth/login` | `user_name`,`user_pwd` | `JsonElement` | 成功下发 3 个 cookie（`user_check` / `user_name` / `user_id`，非 HttpOnly） |
| POST | `v1.auth/register` | `user_name`,`user_pwd`,`user_pwd2`,`uid`,`code` | `JsonElement` | 注册≠登录 |
| GET | `v1.auth/registerSms` | `to`,`ac=phone` | `String` | |
| GET | `v1.auth/findpass` | `to`,`user_pwd`,`user_pwd2`,`code`,`ac`,`type=2` | `String` | **GET 带密码**（历史契约） |
| GET | `v1.auth/findpasssms` | `to`,`ac=phone` | `String` | 与注册短信不同路径 |
| POST | `v1.auth/deviceLogin` | `device_token`,`device_name`,`recovery` | `DeviceLoginDto` | 首调建号；恢复会换 token |
| POST | `v1.auth/logout` | – | `Unit` | 清 cookie 并轮换会话盐 |
| GET | `v1.auth/qrCreate` | – | `{ticket,secret,qr_text,expires_in}` | 网页扫码登录：二维码内容 `starveil://qrlogin?ticket=...`，2 分钟有效 |
| GET | `v1.auth/qrPoll` | `ticket`,`secret` | `{status,user?}` | `pending` / `confirmed` / `expired`；`confirmed` 时下发与登录相同的 3 个 cookie |
| POST | `v1.auth/qrConfirm` | `ticket` | `{status}` | 需 App 登录态；扫码后把票据绑到当前账号，票据一次性 |
| GET | `v1.user/detail` | – | `UserInfoDto` | 未登录 403 |
| POST | `v1.user/index` | `user_nick_name` | `JsonElement` | 白名单字段 |
| GET | `v1.user/favs` | `page`,`limit`,`ulog_type=2` | `PageDto<FavoriteDto>` | |
| POST | `v1.user/ulog` | `id`,`mid=1`,`type=2` | `String` | 加收藏 |
| DELETE | `v1.user/ulog` | `ids`,`type=2` | `String` | `ids` 是影片 id 逗号串 |
| POST | `v1.upload/user` | multipart `file` | `AvatarDto` | 头像，落 `user_portrait` |
| POST | `v1.user/sign` | – | `ScoreDto` | 签到（GET 查状态） |

## 4. 积分 / 任务 / 分享（7）

| 方法 | 路径 | 参数 | 响应 |
|---|---|---|---|
| GET | `v1.user/sign` | – | `SignStateDto` |
| GET | `v1.user/task` | – | `PointsTaskListDto` |
| POST | `v1.user/task` | `task_id` 或 `key`（任务 ID / `sign`/`watch`/`share` 等 action） | `ScoreDto` |
| GET | `v1.user/shareInfo` | – | `ShareInfoDto` |
| POST | `v1.user/shareScore` | – | `ScoreDto` |
| POST | `v1.user/shareScore`(同) | – | 每日首次有效 |
| POST | `v1.user/watchClaim` | – | `{view_seconds,applied,balance}` | 观看奖励（服务端按增量秒数结算） |

## 5. 会员 / 订单 / 支付 / 提现 / 卡密（14）

| 方法 | 路径 | 参数 | 响应 | 备注 |
|---|---|---|---|---|
| GET | `v1.user/groups` | – | `MemberGroupCatalogDto` | `list` 是「组 id → 组」对象；VIP 组键 `"3"`；`plans[].points_price` 为 0 表示该档不支持积分兑换 |
| POST | `v1.user/order` | `plan_id`,`payment`(可空),`price`(可选) | `OrderDto` | 定价取 `member_plan`；`price` 与实价不符回 409，频控 429 |
| GET | `v1.user/order` | `order_code` | `OrderStatusDto` | 同路径不同动词；`order_status`：0 待支付 / 1 已支付 / 2 已退款 / 3 已关闭或失败 |
| GET | `v1.user/orderList` | `page`,`limit` | `{list,total}` | 订单列表 |
| GET | `v1.user/orderDetail` | `order_code`（兼容 `order_no`） | `OrderStatusDto` | 单笔订单 |
| GET | `v1.user/payChannels` | – | `{list}` | 可用支付渠道 |
| POST | `v1.user/redeemPlan` | `plan_id` | `GroupUpgradeDto` | 积分兑换会员：扣积分、按套餐天数加会员；失败 400，`msg` 就是给用户看的那句。旧名 `v1.user/group` 已下线（别名已删，旧客户端会拿到 9001） |
| GET | `v1.user/payTip` | – | `PayTipDto` | 提示文案在 `msg` |
| GET | `v1.user/goldTip` | – | `GoldTipDto` | 最低提现额在 `msg` |
| POST | `v1.user/goldWithdrawApply` | `num`,`type`,`account`,`realname`,`qrcode?` | `WithdrawApplyResultDto` | 只表示已提交 |
| POST | `v1.upload/withdraw` | multipart `file` | `AvatarDto` | 收款码 |
| POST | `v1.user/buy` | `card_no`（必填），`card_pwd`（仅历史两段卡） | `BuyCardResultDto` | 单码卡只发 `card_no`；服务端按 stored pwd 是否为空决定是否校验密码 |
| POST | `v1.shortPlay/unlock` | `vod_id`,`episode_index` | `PlayInfo` | 单集解锁：会员直通 / 扣积分；旧的 `v1.user/buypopedom` 已下线 |
| GET | `v1.user/pay` | （H5 支付页，系统浏览器打开） | HTML | 不在 Retrofit 里 |

## 6. 广告（3 + 1 服务端回调）

| 方法 | 路径 | 参数 | 响应 |
|---|---|---|---|
| POST | `v1.ad/session` | `vod_id`,`episode_number`,`slot` | `AdSessionDto`（`token/seconds/video_url`）；`slot` 缺省落 `sdk_excitation` |
| POST | `v1.ad/progress` | `token`,`position` | `AdProgressDto` | 记录服务端进度心跳；complete 要求进度与真实时长达到门槛 |
| POST | `v1.ad/complete` | `token` | `AdCompleteDto`（`unlocked=1` 才算解锁） | 未看完返回“广告未看完” |
| GET/POST | `v1.ad/ssv` | 广告平台服务端回调 | 纯文本 `ok` |

## 7. 运营内容与版本分发（13）

| 方法 | 路径 | 参数 | 响应 | 备注 |
|---|---|---|---|---|
| GET | `v1.topic/topicList` | – | `PageDto<TopicDto>` | |
| GET | `v1.topic/topicDetail` | `topic_id` | `TopicDetailDto` | |
| GET | `v1.zhibo` | `page`,`limit`,`group` | `LivePageDto` | `limit` 上限 60（iOS 端暂未接入） |
| GET | `v1.zhibo/group` | – | `LiveGroupListDto` | 直播分组 |
| GET | `v1.comment` | `vod_id`,`page`,`limit` | `CommentListDto` | `limit` 夹 1..60；含 `up_count`/`down_count`/`my_vote`/回复引用 |
| POST | `v1.comment` | `vod_id`,`content`,`reply_to?` | `Unit` | 未登录 401；支持回复评论 |
| POST | `v1.comment/vote` | `comment_id`,`vote`（`1`/`up`、`-1`/`down`、`0`/`clear`） | `{up_count,down_count,my_vote}` | 评论点赞/点踩/取消，需登录 |
| POST | `v1.gbook` | `content` | `String` | ≤300 字，60 秒冷却 |
| GET | `v1.main/messages` | `limit` | `{list,total,unread}` | 公告/推送靠 `kind`；`unread` 直接给铃铛 |
| POST | `v1.main/messageRead` | JSON `{ids}` 或表单 `ids` / `message_id` | `Unit` | 批量已读，三种输入都认 |
| GET | `v1.main/version` | `platform` | `VersionDto` | `platform=ios` 取 iOS 最新版（含 `install_mode`、`source_url`，`ota` 模式自动包装为 `itms-services://`），其它按 android；`code=0` 表示未配置 |
| GET | `v1.main/iosSource.json` | – | 裸 JSON（AltStore/SideStore/Feather/轻松签软件源 v2） | 不走 `{code,msg,data}` 壳；仅输出 `ipa_source` 模式的已发布 iOS 版本 |
| GET | `v1.main/iosManifest.plist` | `id`（可选） | 裸 XML（Apple OTA `manifest.plist`） | 不走 `{code,msg,data}` 壳；用于企业签 / 超级签 / Ad-Hoc 签名 IPA 一键覆盖安装 |

## 8. 弹幕（2，v1 家族）

| 方法 | 路径 | 参数 | 响应 |
|---|---|---|---|
| GET | `v1.danmu` | `vod_id`（必填）,`sid`=0,`nid`（必填）,`limit`=200（≤500）,`after_time`,`after_id` | `DanmuListDto`（`{total,list}`，每行带 `pending`） |
| POST | `v1.danmu/add` | `vod_id`,`sid`,`nid`,`text`（1..200 字）,`color`,`at`,`type`=0（0 滚动 / 1 顶部 / 2 底部，其它值 400）,`client_msg_id` | `Unit`（待审；未登录 401、频控 429、参数非法 400） |

> 翻页是 keyset（`after_time` + `after_id` 上一页末条），不是 offset：弹幕持续增长，offset 会在新弹幕插入后重复或漏条。旧的 `/api.php/danmaku/*` 兼容接口已从服务端删除。

## 9. AI 助手与埋点（3）

| 方法 | 路径 | 参数 | 响应 | 备注 |
|---|---|---|---|---|
| POST | `v1.assistant/chat` | JSON `{message,platform}` | SSE 流 `data: {type,...}` | 走 `sf_assistant` 会话 cookie；不走 `{code,msg,data}` 壳 |
| POST | `v1.assistant/wishlist` | JSON `{vod_name,vod_year?,type_name?}` | `{hits}` | 未收录求片收录（IP 频控），沉淀到后台求片榜 |
| POST | `v1.client/event` | `event`,`vod_id`,`target`,`position`,`platform` | HTTP `204` 空 body | 轻量事件埋点，不走统一 `{code,msg,data}` 壳 |

---

## 10. 后端实现时的坑（来自客户端注释）

1. `login` / `register` 的 `data` 必须是宽松类型（客户端用 `JsonElement` 接），不要改成固定对象。
2. `v1.vod` 一个路由四种语义（列表/筛选/搜索/短剧分类），参数错一个就静默返回全量。
3. `v1.user/order` GET/POST 同路径、响应不同，路由实现不能只按路径匹配。
4. `v1.user/sign`、`v1.user/task` 同样 GET/POST 复用。
5. `v1.vod/vodphb` 只有 `list` 没有 total，不能按分页壳解析；`vodPhbAll` 是 `{zhui,list}`。
6. `findpass` 用 GET 传密码 —— 新后端必须原样接受（改 POST 需要发版）。
7. 收藏删除的 `ids` 是影片 id 串，不是 `ulog_id`。
8. `viewSeconds` 是增量秒数；旧数据里有双倍虚增，迁移时按历史值原样保留，不做回溯修正。
9. `v1.assistant/chat` 返回 SSE 流、`v1.client/event` 返回 HTTP `204` 空响应体、`v1.main/iosSource.json` 返回软件源裸 JSON、`v1.main/iosManifest.plist` 返回 Apple OTA XML plist，这四条接口不走 `{code,msg,data}` 统一响应壳。
10. 所有 `type_id=0` 表示"全部/全局"，不是"未分类"。首页运营位（banner/category/links/featured/hot/guess）的 0 只取 `category_id=0` 的首页配置；分类 N 额外叠加 N 自己的配置，不会把其它分类串进来。

---

## 11. 数据来源（独立后端）

| 清单分区 | 数据来源 |
|---|---|
| 1 启动与首页 | `home_block` / `banner` / `card` / `vod` / `trailer` |
| 2 影片/榜单/进度 | `category` / `vod` / `vod_episode` / `play_log` |
| 3 鉴权与用户 | `account` |
| 4 积分任务 | `task` / `task_log` / `points_ledger` |
| 5 会员订单支付 | `account_group` / `order` / `card` |
| 6 广告 | `ad_session` |
| 7 运营内容 | `home_block` / `home_link` / `card` / `comment` / `comment_vote` |
| 8 弹幕 | `danmaku`（`v1.danmu`，无兼容层） |
| 9 AI 助手与求片 | `assistant_usage` / `assistant_wishlist` |
