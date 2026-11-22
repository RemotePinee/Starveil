# 客户端 ↔ 服务端 ↔ 运营后台 对接全景

> 基线：2026-11-20，Android `feature/*` + `starveil-server` 工作树。
> 用途：web 端实施、后台配置核对、联调验收。
> 结论只写能在仓库里定位的事实；推测标 `[推断]`。

---

## 0. 十条结论

1. 客户端实际调用 **63 个 Retrofit 方法 / 57 个路径常量**（`core/network/.../ApiPaths.kt` + 12 个 `*Api.kt`）；服务端注册 **91 个 `v1.*` action**（含别名与同路径多动词）。
2. 鉴权是 3 个 cookie：`user_check` / `user_name` / `user_id`，全部非 HttpOnly（客户端要读），服务端用库里的盐重算 `user_check` 做校验（`internal/transport/handlers/account_dto.go:62`）。后端不开 CORS，web 必须同源。
3. `v1.main/startup` 是"后台 → 客户端"的总控面：30 个顶层字段，决定皮肤、首页模块顺序、底栏、登录方式、付费能力位、短剧分类、支付渠道、广告位、详情页区块。
4. 内容控制是"后台写表 → 客户端读聚合"：`banner` / `home_block` / `home_block_vod` / `home_link` / `category` / `player` / `member_plan` / `pay_channel` / `app_version` / `message`。
5. 付费判定全在服务端：详情按集置 `locked`，有试看窗口时下发**按窗口签名**的地址、没窗口时清空 URL；判定故障置 `gate_degraded`。`checkVodTrySee` 下发能力位，`v1.vod/playUrl` 按同一规则签单集（`internal/service/playgate.go:190`、`client_extra.go:44`）。
6. 两处契约断裂已修复（2026-11-20）：`v1.ad/session` 客户端补 `slot`、服务端空值兼容；`v1.user/buy` 回归单码（card_no 即卡密，card_pwd 仅历史两段卡）。详见 §10。
7. 后台"看着能配、实际不生效"的键已收敛：广告位点击地址/副标题、TradPlus 六个位、隐私文案现在都有出口；激励视频原本已由 startup handler 接线。`session_secret`、`register_require_sms`、`device_recovery_salt`、`ad_sdk_appid` 已从后台表单移除。站点六个字段由 `v1.main/site` 下发。
8. 客户端不消费的 6 个启动字段已删除（§6.1）：`app_cc_fd_jc`、`app_home_ads`、`vip_close_ad`、`app_user_adurl`、`vip_purchase`、`online_recharge` 不再下发；`setting` 行由迁移 0066 清理。
9. 服务端已可用、客户端未接：`v1.vod/playUrl`、`v1.user/payChannels`、`orderList`、`orderDetail`、`goldWithdraw`、`v1.zhibo/group`、`v1.auth/logout`、`v1.user/watchClaim`。web 应直接用。
10. `/play/{vod}/{sid}/{nid}` 是**无登录态分享页**：锁定集提示"去 App 解锁"，JSON 解析线路明确不支持 web（`internal/transport/handlers/web_play.go:95`）。

---

## 1. 鉴权与会话

| 项 | 事实 |
|---|---|
| 登录态 | 3 个 cookie：`user_check` / `user_name` / `user_id`；均非 HttpOnly（客户端要读），校验权在服务端（重算 `user_check`） |
| 属性 | `Path=/`、`SameSite=Lax`、`MaxAge=30d`、`Secure` 按 `X-Forwarded-Proto` 决定（`account_dto.go:62`）；登出清 cookie 用 Strict（`account_session.go:24`） |
| 登出 | `POST v1.auth/logout` 已实现（`auth_sms.go:26`），契约文档缺失、Android 未接 |
| 设备登录 | `v1.auth/deviceLogin`，首调建号；web 不要用，网页会话不占设备位 |
| 后台 | `/admin/api/` 独立 session + CSRF 双提交（`admin_router.go:220`），与 C 端 cookie 无关 |
| CORS | 未启用；任何跨源 web 都需要额外改后端，本方案不这么做 |
| 后台前缀 | `ADMIN_BASE`（默认 `/admin/`）：Go 的接口前缀、cookie Path、admin 构建 base、nginx location 四处同源 |

---

## 2. 客户端接口全表

方法列：G=GET，P=POST，D=DELETE。`web` 列：首版是否必须实现。

### 2.1 启动与首页

| 路径 | 方法 | 参数 | 响应要点 | 服务端 | web |
|---|---|---|---|---|---|
| `v1.main/startup` | G | – | 30 个顶层字段启动配置（§3） | `handlers/startup_dto.go` | 必须 |
| `v1.main/site` | G | – | `{name,url,logo,icp,keywords,description}` | `handlers/home.go:65` | 必须（Web 页头/SEO） |
| `v1.main/banner` | G | `type_id` | `{list:[{id,title,subtitle,pic,vod_id,url,style}]}` | `client_content.go` | 必须 |
| `v1.main/category` | G | `type_id`、`need_vod` | `{list:[{id,title,subtitle,layout,vods[]}]}` | 同上 | 必须 |
| `v1.main/links` | G | `type_id` | `{list:[{title,subtitle,bg,target_type,target_id,url}]}` | 同上 | 必须 |
| `v1.main/featured` | G | `type_id` | `{title,subtitle,vods[]}` | 同上 | 必须 |
| `v1.main/hot` | G | `type_id` | 同上 | 同上 | 必须 |
| `v1.main/guess` | G | `type_id` | 同上 | 同上 | 必须 |
| `v1.main/push` | G | – | `{count}` 未读数，需登录 | `client_content.go:249` | 可选（铃铛） |
| `v1.main/messages` | G | `limit` | `{list,total,unread}` | `client_content.go:230` | 必须 |
| `v1.main/messageRead` | P | JSON `{ids:[]}` 或表单 `ids` / `message_id` | 已读 | `client_content.go:266` | 必须 |
| `v1.main/version` | G | `platform`（`ios`/其它=android） | `{code,name,url,sha256,force,changelog}` | `client_content.go:320` | web 不用 |

> SEO 页面（不是 JSON 接口）：`GET /vod/{id}`、`/sitemap.xml`、`/robots.txt` 由 `handlers/seo.go` + `web/vodpage` 提供；`/robots.txt` 的 `Disallow` 跟随 `ADMIN_BASE`。

### 2.2 影片 / 分类 / 搜索 / 榜单 / 进度

| 路径 | 方法 | 参数 | 响应要点 | web |
|---|---|---|---|---|
| `v1.vod` | G | `type,page,limit,class,area,year,lang,by,type_ids` 或 `wd` | 分页 `{list,total,...}`；一个路由四种语义 | 必须 |
| `v1.vod/detail` | G | `vod_id,rel_limit` | 详情 + 三层播放列表；每集 `locked`/`url` 已按付费墙处理；`gate_degraded` | 必须 |
| `v1.vod/types` | G | – | 分类树/筛选项 | 必须 |
| `v1.vod/vodphb` | G | `order_by,type,page,limit,days` | `{list}`，**无 total** | 必须 |
| `v1.vod/vodPhbAll` | G | `order_by,limit,days` | `{zhui,list:[{vod_type_id,vod_type_name,vod_list}]}` | 必须 |
| `v1.vod/play` | P | `vod_id` | `{ok:true}`；榜单热度唯一来源 | 必须（起播上报） |
| `v1.vod/playUrl` | G | `vod_id,sid,nid` | `{url,episode_index,locked,try_see_seconds,points_price,points_balance,unlocked}`；签名/试看 | 必须（客户端未接） |
| `v1.vod/videoProgress` | G/P | GET `vod_id`；POST `vod_id,source_index,episode_index,progress,vod_name,vod_pic` | 进度读写 | 必须 |
| `v1.user/videoProgressList` | G | `limit` | `{list:[{vod_id,vod_name,vod_pic,type_name,vod_class,source_index,episode_index,progress_sec,updated_at}]}` | 必须（继续观看） |
| `v1.user/viewSeconds` | P | `view_seconds`（增量） | 积分奖励 | 可选 |

### 2.3 账号

| 路径 | 方法 | 参数 | 备注 | web |
|---|---|---|---|---|
| `v1.auth/login` | P | `user_name,user_pwd` | 成功下发 cookie | 必须 |
| `v1.auth/register` | P | `user_name,user_pwd,user_pwd2,uid,code` | 注册≠登录 | 必须 |
| `v1.auth/registerSms` | G | `to,ac=phone` | 验证码 | 必须 |
| `v1.auth/findpass` | G/P | `to,user_pwd,user_pwd2,code,ac,type=2` | **GET 带密码**（历史契约） | 必须 |
| `v1.auth/findpasssms` | G | `to,ac=phone` | 与注册短信不同路径 | 必须 |
| `v1.auth/deviceLogin` | P | `device_token,device_name,recovery` | web 不做 | 不做 |
| `v1.auth/logout` | P | – | 服务端已实现，契约文档缺失 | 必须 |
| `v1.user/detail` | G | – | 资料/积分/会员 | 必须 |
| `v1.user/index` | P | `user_nick_name` | 白名单字段 | 必须 |
| `v1.upload/user` | P | multipart `file` | 头像 | 必须 |
| `v1.user/favs` | G | `page,limit,ulog_type=2` | 收藏 | 必须 |
| `v1.user/ulog` | P/D | POST `id,mid=1,type=2`；DELETE `ids,type=2` | 收藏增删 | 必须 |
| `v1.user/sign` | G/P | – | 签到状态/签到 | 必须 |
| `v1.user/task` | G/P | POST `key=watch` | 任务列表/领取 | 必须 |
| `v1.user/watchClaim` | P | – | 观看奖励，契约文档缺失 | 可选 |
| `v1.user/shareInfo` | G | – | 分享信息 | 必须 |
| `v1.user/shareScore` | P | – | 每日首次有效 | 必须 |

### 2.4 会员 / 支付 / 提现 / 卡密

| 路径 | 方法 | 参数 | 备注 | web |
|---|---|---|---|---|
| `v1.user/groups` | G | – | 会员组 + 套餐 `{list,plans[]}`；`points_price=0` 表示不支持积分兑换 | 必须 |
| `v1.user/order` | P | `plan_id,payment,price?` | 下单；价格不符 409，频控 429 | 必须 |
| `v1.user/order` | G | `order_code` | 查单；`order_status` 0/1/2/3 | 必须（轮询） |
| `v1.user/orderList` | G | `page,limit` | 订单列表，客户端未接 | 必须 |
| `v1.user/orderDetail` | G | `order_code`（兼容 `order_no`） | 客户端未接 | 可选 |
| `v1.user/payChannels` | G | – | 支付渠道，客户端未接 | 可选（startup 已带） |
| `v1.user/redeemPlan` | P | `plan_id` | 积分兑换会员 | 必须 |
| `v1.user/payTip` | G | – | 文案在 `msg` | 必须 |
| `v1.user/goldTip` | G | – | 最低提现额在 `msg` | 必须 |
| `v1.user/goldWithdrawApply` | P | `num,type,account,realname,qrcode?` | 只表示已提交 | 必须 |
| `v1.user/goldWithdraw` | G | `limit` | 提现记录，客户端未接 | 可选 |
| `v1.upload/withdraw` | P | multipart `file` | 收款码 | 必须 |
| `v1.user/buy` | P | `card_no`（必填），`card_pwd`（历史两段卡） | 单码卡只发 `card_no`；带 `卡号-密码` 时拆两段 | 必须 |
| `v1.user/pay` | G | – | H5 支付页（系统浏览器） | 必须 |

### 2.5 付费墙 / 试看 / 解锁 / 广告

| 路径 | 方法 | 参数 | 响应 | 说明 |
|---|---|---|---|---|
| `v1.user/checkVodTrySee` | G | `id`（兼容 `vod_id`）,`nid` | `{code,msg,trysee_seconds,status,member_enabled,can_vip,can_points,can_ad,points_price}` | 游客可调；能力位显式 0/1 |
| `v1.shortPlay/unlock` | P | `vod_id,episode_index` | `{url,locked,try_see_seconds,points_price,points_balance,unlocked}` | 会员直通/扣积分 |
| `v1.ad/session` | P | `vod_id,episode_number,slot` | `{token,seconds,video_url}` | 客户端显式带 `sdk_excitation`；服务端空值兼容 |
| `v1.ad/progress` | P | `token,position` | `{ok:1}` | 记录进度心跳；complete 会复核进度与真实时长 |
| `v1.ad/complete` | P | `token` | `{unlocked:1}` | 核销并写解锁记录；需 progress/真实时长达到 required_sec |

### 2.6 内容 / 社区

| 路径 | 方法 | 参数 | 状态机 | web |
|---|---|---|---|---|
| `v1.topic/topicList` | G | – | `published` | 必须 |
| `v1.topic/topicDetail` | G | `topic_id` | – | 必须 |
| `v1.zhibo` | G | `page,limit,group` | `limit≤60` | 必须 |
| `v1.zhibo/group` | G | – | 分组；客户端未接 | 可选 |
| `v1.comment` | G | `vod_id,page,limit` | `published` + 本人 `pending` | 必须 |
| `v1.comment` | P | `vod_id,content` | 新评论入 `pending` | 必须 |
| `v1.gbook` | P | `content` | 入 `published`（留言默认公开） | 必须 |
| `v1.danmu` | G | `vod_id,sid,nid,limit,after_time,after_id` | keyset；`pending` 仅本人可见 | 必须 |
| `v1.danmu/add` | P | `vod_id,sid,nid,text,color,at,type,client_msg_id` | 入待审；`client_msg_id` 幂等 | 必须 |

### 2.7 服务端已注册、客户端未用

| 路径 | 用途 | web 建议 |
|---|---|---|
| `v1.vod/playUrl` | 按集签名地址 + 试看/解锁 | **直接用**，不要用 detail 里的原始 url |
| `v1.auth/logout` | 清 cookie + 轮换会话盐 | 用 |
| `v1.user/orderList` / `orderDetail` | 订单列表/详情 | 用 |
| `v1.user/payChannels` | 支付渠道 | 可用 startup.payments 代替 |
| `v1.user/goldWithdraw` | 提现记录 | 用 |
| `v1.zhibo/group` | 直播分组 | 用 |
| `v1.user/watchClaim` | 观看奖励 | 可选 |
| `v1.topic/index` `v1.topic/detail` | 旧名别名 | 不用 |
| `v1.comment/index` `v1.comment/add` 等 | 旧名别名 | 不用 |

---

## 3. 启动配置字段表

后台键 → 下发字段 → 客户端映射（`core/network/.../mapper/StartupMapper.kt`）→ 默认 → 效果。

| 后台键 | JSON | 客户端字段 | 默认 | 效果 |
|---|---|---|---|---|
| `site_name` | `name` | – | `""` | 站点名；App 不读，web 与分享页用它做标题（2026-11-20 起下发） |
| `app_theme_ui` | `app_theme_ui` | `skin` | `"1"` | 皮肤 1–5，主题层选色板 |
| `app_banner_style` | `app_banner_style` | `bannerStyleCode` | – | 首页轮播样式 |
| `app_ui_tab_fun` | `app_ui_tab_fun` | `secondTab` 兜底 | `"1"` | 后台已下掉，仅在 `bottom_tabs` 为空时兜底 |
| `ui_home_data` | `ui_home_data` | `homeCardColumns` | `"3"` | `"2"` = 两列，否则三列 |
| `ui_home_topbg` | `ui_home_topbg` | `topBarUsesBanner` | `"0"` | 顶栏用轮播图 |
| `app_ui_home_small_icons` | `app_ui_home_small_icons` | `appUiHomeSmallIcons` | `"1"` | 首页小图标 |
| `app_play_recommend` | `app_play_recommend` | `playRecommendEnabled` | `"1"` | 播放页相关推荐 |
| `app_detail_autoplay` | `app_detail_autoplay` | `detailAutoplay` | `"1"` | 进详情自动起播 |
| `app_force_login` | `force_login` | `forceLogin` | `"0"` | 冷启动锁全屏登录 |
| `member_enabled` | `member_enabled` | `memberEnabled` | `"1"` | 只隐藏售卖入口；历史会员权益照旧 |
| `push_enabled` | `push_enabled` | `pushEnabled` | `"0"` | 首页是否请求 `v1.main/push` |
| `login_modes` | `login_modes` | `loginMethods` | `device,password` | 登录页渲染哪些方式 |
| `register_modes` | `register_modes` | `registerMethods` | `account` | 注册方式 |
| `login_default` | `login_default` | `loginDefaultMethod` | `device` | 默认选中的登录方式 |
| `device_recovery` | `device_recovery` | `deviceRecoveryEnabled` | `"1"` | 设备找回 |
| `agreement_url` | `agreement_url` | `agreementUrl` | `""` | 空 = "页面建设中" |
| `privacy_url` | `privacy_url` | `privacyUrl` | `""` | 同上 |
| `search_hot` | `search_hot` | `searchHot` | `[]` | 搜索热搜词 |
| `home_modules` | `home_modules` | `homeModules` | `[]` | 首页模块顺序；空 = 全量默认 |
| `bottom_tabs` | `bottom_tabs` | `bottomTabs` | `[]` | 底栏菜单；空 = 内置五栏 |
| `bottom_tab_icons` | `bottom_tab_icons` | `bottomTabIcons` | `"1"` | 底栏图标开关 |
| `shortplay_type_id` | `shortplay_type_id` + `shortplay_types` | `shortplayTypes` | – | 短剧分类；逗号串 |
| `shortplay_tab_type_ids` | `shortplay_tabs` | `shortplayTabs` | `[]` | 顶部 tab 3–6 个 |
| –（由分类树生成） | `shortplay_categories` | `shortplayCategories` | `[]` | 两级分类树 |
| `shortplay_search_type_id` | `shortplay_search_type_id` | `shortplaySearchTypeId` | `0` | 短剧搜索父分类 |
| `detail_recommend/score/comment` | `detail_sections` | `detailSections` | `1/1/1` | 详情页三区块 |
| `pay_channel` 表 | `payments` | `payments` | `[]` | 支付渠道（`status=published`） |
| `ad_*` | `ads` | `ads` | 空位 | 开屏/信息流/暂停/横幅/激励；`status==1 && (image 或 title/subtitle 非空)` 才展示；App 按位 id/素材，Web 只按素材 |
| `ad_enabled` | `ads.*.status` | 各广告位 | `1` | 总开关 |
| `ad_consent_text` | `ads.ad_consent_text`（映射见 `StartupMapper` 的 ads） | 同意文案 | 内置 | 首启隐私弹窗 |

---

## 4. 字段级语义

### 4.1 首页内容

- 轮播/首页栏目/快捷入口都按 `status='published'` + `sort` 过滤（`internal/repo/mysql/home.go`）。
- 首页运营位分类口径一致：`type_id=0` 只取 `category_id=0`（首页/全局）；`type_id=N` 叠加 N 自己的配置。Web 首页不传 `type_id`，因此只看全局配置。
- `home_block` 是首页内容组，按 `slot` 区分用途：`home` 是首页栏目，走 `v1.main/category`；`featured/hot/guess` 是三个固定推荐位，优先取该 slot + 当前分类自己的组，没有才回落到全局组，组空则回默认标题 + 空数组（`internal/service/home.go`）。专题页不在这张表里，见 `topic` / `topic_vod`。
- 快捷入口 `target_type`：`vod`/`url`/分类；客户端自行路由（`app/.../HomeEntryRouting.kt`）。后台保存后 `home_link.category_id` 与 banner / home_block 同口径。
- `home_modules` 九个合法值：`banner/featured/links/blocks/hot/continue/topic/live/guess`（`core/model/.../HomeContent.kt:51`）；未知值客户端跳过。
- 专题是独立内容实体（`topic` + `topic_vod`，`v1.topic/topicList` / `topicDetail`，Web `/topic`、`/topic/:id`），不是 `home_block`；首页的 `blocks` 模块直接展示影片，`topic` 模块展示专题入口。

### 4.2 列表与筛选

- `v1.vod` 一个路由四种语义：分类列表、筛选（`class/area/year/lang/by`）、搜索（`wd`）、短剧分类（`type_ids`）。
- 参数写错不会报错，会静默返回全量——web 端每个参数都要有契约测试。
- `limit` 服务端有上限；`page` 1 起。

### 4.3 详情与播放

- 详情返回三层：线路（`sid` 0 起）→ 集（`nid` 1 起）→ 地址。
- 线路字段：`from`（标识）、`show`（显示名）、`need_parse`（0 直链 / 1 解析）、`parse_url`、`parse_json_url`、`player_info`；后台「播放器」页维护。
- 付费墙开启时，未解锁集 `locked=true`：配了试看窗口 → `url` 是按窗口签名的短地址；没配窗口 → `url` 为空。判定失败整片锁住并置 `gate_degraded=true`（`handlers/vod.go:119`、`service/playgate.go:190`）。
- `/play/{vod}/{sid}/{nid}` 复用同一套判定，但**没有登录入口**：锁定集文案是"需要会员或在 App 内解锁"；`PlayKindJSON` 明确提示 web 无法播放（`handlers/web_play.go:84`）。

### 4.4 付费墙 / 试看 / 解锁（web 必须逐条复刻）

- 付费墙关：所有集直接可播，试看与积分逻辑不参与（`service/client_extra.go:82`）。
- 开：`canPlay` = 已解锁 || 会员；否则 `withTrySee`。
- 试看窗口：`trysee_minutes` 优先，空则 `cdn_trysee_minutes`；服务端换算成**秒**下发。
- 没接 CDN：试看期发完整地址，客户端到点停；接 CDN：按窗口长度签短地址，到点 403（`service/client_extra.go:223`）。
- 能力位：`checkVodTrySee` 只对"需解锁"的集下发 `can_vip/can_points/can_ad`，且显式 0/1；`can_points` 还要求单价 > 0（`handlers/client_ops.go:291`）。
- 单集解锁：`v1.shortPlay/unlock`，会员直通、否则扣 `episode_points`；单价 0 回"暂未开放"。
- 广告解锁：会话必须带 `slot`；当前客户端没带，链路断（§0.6）。

### 4.5 进度与榜单

- 起播打 `v1.vod/play`（只累计，不阻塞）。
- 进度：`source_index` / `episode_index` 原样存取；`progress` 秒。
- `v1.user/viewSeconds` 传**增量**秒数，不是累计。
- 榜单窗口由 `order_by` 决定：`vod_hits_day/week/month desc`；其它值按总榜（`handlers/client_content.go:91`）。

### 4.6 社区状态机

- 评论：`published` 公开；新评论 `pending`，仅作者自己可见（`repo/mysql/client_ops.go:81`）。
- 留言：新留言直接 `published`。
- 弹幕：`danmaku_status=1` 公开；`0` 仅作者自己可见且 `pending=true`（`client_ops.go:275`）。
- 后台审核动作：`comments/status`、`gbook/status`、`danmaku/status`，支持单条与批量。

---

## 5. 后台控制点

| 后台动作 | 写入 | 客户端可见效果 |
|---|---|---|
| `PUT /admin/api/settings` | `setting` 表（仅已存在键） | 下一次 `startup` 生效（App 有进程内缓存，见 §8）；`site_*` 走 `v1.main/site`；Web 同时消费 `ad_*`、`detail_*`、`login/register_modes`、`search_hot`、协议地址 |
| `home/banners` | `banner` | `v1.main/banner` |
| `home/blocks` | `home_block` + `home_block_vod` | `v1.main/category`、`featured/hot/guess` |
| `home/links` | `home_link` | `v1.main/links` |
| `categories` | `category` | 分类树、筛选项、短剧分类 |
| `groups` / `plans` | `account_group` / `member_plan` | `v1.user/groups`、下单价格、积分兑换 |
| `players` | `player` | 详情线路 `need_parse` / `parse_url` / 显示名 |
| `paychannels` | `pay_channel` | `startup.payments`、下单可选渠道 |
| `versions` | `app_version` | `v1.main/version`（强制 https + sha256） |
| `messages` | `message` | `v1.main/messages`、`push` 未读数 |
| `comments/status` 等 | `comment` / `gbook` / `danmaku` | 列表可见性 |
| `users` | `account.group_id` / `status` | 会员权益、封禁 |
| `vods/update` | `vod.status` / `category_id` | 列表/详情可见性（**只此两列**） |
| `topics` / `live` / `live/groups` | `topic` / `live` | 专题、直播页 |
| `cards` | `card` | 卡密兑换（当前客户端参数缺失，见 §0.6） |
| `orders/status`、`refunds/*`、`orders/force-settle` | `order` | 权益发放/退款 |
| `withdraws/review` | `withdraw` | 提现状态 |
| `cron` / `collect/*` | 采集队列/任务 | 内容入库（间接影响所有列表） |

---

## 6. 双向死开关

### 6.1 旧启动字段（已删除）

六个字段已从客户端 DTO、服务端响应和 `setting` 表（迁移 `0066_drop_unused_startup_settings.sql`）中移除，不再为旧客户端保留。

| 字段 | 旧版用途（按字段名与旧后端默认值还原） | 处理 |
|---|---|---|
| `app_cc_fd_jc` | 旧模板的“客户端完整性/版权检测”标记，默认 `1`（客户端曾命名为 `copyrightFlag`） | 删除；`[推断]` 语义最不确定 |
| `app_home_ads` | 首页广告开关，默认 `0` | 删除；统一由 `startup.ads` 五个广告位控制 |
| `vip_close_ad` | 旧版“VIP 免广告”开关，默认 `0` | 删除；免广告改由 `AdPolicy.shouldShowAds(isVip)` + 资料流默认生效 |
| `app_user_adurl` | “我的”页广告位跳转地址，默认空 | 删除；新客户端「我的」页没有广告位 |
| `vip_purchase` | 会员购买入口开关，默认 `1` | 删除；新客户端只看 `member_enabled` |
| `online_recharge` | “在线充值”入口开关，默认 `1` | 删除；入口由 `pay_tip_url` 是否为空决定（卡密下方的 `TipsBlock`） |

> VIP 免广告：`UserRepository.profileFlow()` 的 `isVip` + `AdPolicy.shouldShowAds` 在 `StarveilNavHost` 整块过滤广告位。冷启动首次拉资料前（进程刚起、无缓存）VIP 仍可能看到一次开屏，资料回来后立即生效。

### 6.2 后台可配、服务端不读（已收敛）

原先 21 个"填了不起作用"的键里，广告点击地址/副标题、TradPlus 六个位、隐私文案已在 `startupAds` / `toAdsDTO` 接线；`session_secret`、`register_require_sms`、`device_recovery_salt`、`ad_sdk_appid` 已从 `starveil-server/frontend/admin/src/features/settings/schema.ts` 移除。

`site_*` 六个字段已接线：`site_name` 同时随 `startup.name` 下发，其余五个走 `GET v1.main/site`（`settings` → `SiteResp`）。

### 6.3 表单层重复键（已修复）

`ad_reward_image` 与 `ad_banner_image` 的重复条目已删除，各自只保留 `type: 'image'` 的一项。

### 6.4 映射层丢失（已修复）

`name`、`ads.ad_consent_text`、`ads.tradplus` 现在都由 `startupDisplay` / `startupAds` / `toAdsDTO` 下发；`ads.ad_reward_video` 原本就由 startup handler 用 `adRewardVideoFrom` 覆盖（本次未改，避免出现第二份"上传优先"规则）。测试：

- `internal/transport/handlers/startup_dto_test.go`（`TestStartupCarriesAdsAndSiteName`）
- `internal/service/startup_test.go`（`TestStartupAdsWiresEveryAdminField`）

---

## 7. 契约文档缺口（已补齐）

`docs/api-endpoints.md` 已补：`v1.auth/logout`、`v1.vod/play`、`v1.vod/playUrl`、`v1.main/push`、`v1.shortPlay/unlock`、`v1.user/payChannels`、`v1.user/orderList`、`v1.user/orderDetail`、`v1.zhibo/group`、`v1.user/watchClaim`；同时修正了登录 cookie 数量、卡密参数、广告 `slot`、消息与版本参数。

---

## 8. 对 web 的硬约束

1. **同源**：后端无 CORS，web 必须和 `/api/` 同域；cookie 直接复用，不要另造 token。
2. **form-urlencoded**：所有 POST 用表单编码，`messageRead` 例外（也接受 JSON）。
3. **启动配置只信 `startup`**：皮肤、模块顺序、底栏、登录方式、能力位都以它为准，不要在前端写死业务开关。
4. **播放地址走 `v1.vod/playUrl`**：详情里的 url 在无试看窗口时为空，有窗口时只是按窗口签名的短地址；`playUrl` 是单集唯一权威口径。
5. **付费按钮按能力位渲染**：`can_vip/can_points/can_ad`，不要用全局设置自行推断。
6. **403 要重取地址**：CDN 签名过期是正常路径（客户端 `onAuthExpired` 同款处理）。
7. **待审内容只有作者可见**：评论/弹幕列表里 `pending` 要保留展示，否则用户以为丢了。
8. **登出用 `v1.auth/logout`**：清 cookie 同时轮换会话盐。
9. **不要用 `v1.main/version` 做 web 版本控制**：它是 App 安装包更新接口。
10. **站点信息走 `GET v1.main/site`**：名称、URL、Logo、备案、关键词、描述一次取齐；`startup.name` 也带站点名，但完整页头/SEO 用 site 接口。

---

## 9. 联调验收清单

- [ ] 后台改皮肤 1–5，冷启动后 App/web 主题变化。
- [ ] 后台拖拽 `home_modules`，首页顺序变化；空数组回到默认顺序。
- [ ] 后台改 `bottom_tabs`，底栏项/顺序/可见性变化；`member_enabled=0` 时会员入口消失。
- [ ] 后台改 `detail_sections`，详情页推荐/评分/评论三块按开关显隐。
- [ ] 后台改 `shortplay_type_id` / `shortplay_tab_type_ids`，短剧页分类与顶部 tab 变化。
- [ ] 后台改 `search_hot`，搜索页热搜词变化。
- [ ] 后台改 `login_modes` / `register_modes`，登录/注册页方式变化。
- [ ] 后台关 `paywall_enabled`，所有集直接可播；开则按试看窗口。
- [ ] 后台改 `episode_points`，试看浮层单价与扣费一致；0 时积分按钮消失。
- [ ] 后台关 `cdn_enabled`，地址原样下发；开则地址带签名且试看到期 403。
- [ ] 后台改 `member_enabled`，`checkVodTrySee.can_vip` 同步变化。
- [ ] 后台改支付渠道，`startup.payments` 与下单渠道一致。
- [ ] 后台发布新版本，`v1.main/version` 的 `force`/`sha256` 正确。
- [ ] 后台发消息，`messages` 的 `total`/`unread` 与铃铛一致。
- [ ] 后台审核评论/弹幕，公开列表与本人待审视图符合 §4.6。
- [ ] 后台下线影片（`status` 非 published），列表/详情/收藏/历史全部不出现。
- [ ] 起播上报后，日榜/周榜/月榜名次变化。
- [ ] 未登录游客调 `checkVodTrySee`，能力位仍是显式 0/1。
- [ ] 付费墙开启时未解锁集 `locked=true`：无试看窗口 `url` 为空，有窗口则是按窗口签名的短地址。
- [ ] 付费墙判定故障时 `gate_degraded=true`，客户端自动重拉一次。

---

## 10. 本轮修复记录（2026-11-20）

| 问题 | 修复 | 验证 |
|---|---|---|
| `v1.ad/session` 缺 `slot` | 客户端 `DefaultAdUnlockRepository` 显式发 `sdk_excitation`；服务端空值落默认位并限制 64 字节 | `AdUnlockContractTest`、`TestAdSessionDefaultsMissingSlot` |
| `v1.user/buy` 缺 `card_no` | 服务端改为单码：生成 16 位 Base32 写 card_no、card_pwd 留空；核验按 stored pwd 是否为空决定；客户端回到一个输入框，历史两段卡用分隔符拆分 | `PayContractTest`、`PayCardRedeemTest`、`DefaultPayRepositoryTest`、`TestRandomCardCodeShape` |
| 站点名不下发 | `StartupResp` 增加 `name`，`startupDisplay` 映射 `site_name` | `TestStartupCarriesAdsAndSiteName` |
| 广告位点击地址/副标题丢失 | `startupAds` 把 `ad_*_url` / `ad_feed_subtitle` 写进 slot，`toAdSlotDTO` 映射 `url`/`subtitle` | `TestStartupAdsWiresEveryAdminField` |
| 隐私文案/TradPlus 丢失 | `toAdsDTO` 填 `AdConsentText` / `TradPlus`；`startupAds` 组装同名键 | 同上 |
| 站点五个字段无出口 | 新增 `GET v1.main/site`（`SiteResp`），`site_name` 同时随 `startup.name` 下发 | `TestToSiteDTO` |
| SEO 无入口 | Go 渲染 `/vod/{id}`、`/sitemap.xml`、`/robots.txt`；sitemap 10 分钟缓存 | `TestSEO*` |
| 后台前缀写死 | `ADMIN_BASE` 贯通 Go 接口/cookie、admin Vite base、nginx；`robots` 的 Disallow 跟随后台前缀 | `TestNormalizeAdminBase`、`TestAdminRouterBasePrefixes` |
| VIP 仍看到广告 | `UserRepository.profileFlow()` 暴露 `isVip`，`StarveilNavHost` 用 `AdPolicy.shouldShowAds` 把广告位整块换成 `NONE` | `DefaultUserRepositoryTest` |
| 后台死开关 | 移除 `session_secret`、`register_require_sms`、`device_recovery_salt`、`ad_sdk_appid`；重复的 `ad_reward_image`/`ad_banner_image` 去重 | `npm run gate` |
| 六个客户端不消费字段 | 从 `StartupResp`、`StartupDto`、`startupFlags` 删除；迁移 0066 删 `setting` 行；契约快照已重生成 | `TestStartupMapsToClientContract`、`go test` |
| 契约文档缺 10 个 action | `docs/api-endpoints.md` 补齐并修正 cookie 数量、卡密参数、`slot`、消息/版本参数 | 文档审阅 |
| 提现收款码可被 nginx 直接读出 | `deploy/nginx.conf` 的 `/uploads/`、`/upload/` 改为反代到 Go，走归属校验 | 配置审阅 |
| 后台跨站写请求 | `ServeHTTP` 对非 GET 请求校验 `Origin` / `Sec-Fetch-Site`，非浏览器客户端（无这两个头）放行 | `admin_origin_test.go` |

### 仍未处理（需要产品或后端决策）

1. ~~后台卡密页只展示 card_no~~ 已修复：列表新增“卡密”列与“复制卡密”按钮。
2. ~~`site_*` 无 API 出口~~ 已修复：`GET /api/v1.main/site` 下发 URL/Logo/备案/关键词/描述，站点名同时随 `startup.name` 下发。
3. ~~六个不消费的启动字段~~ 已删除：DTO、服务端响应、`setting` 行（迁移 0066）全部清理，不再为旧客户端保留。
