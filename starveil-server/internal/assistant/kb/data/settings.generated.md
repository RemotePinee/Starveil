---
title: 设置项总览
kind: reference
description: 全部后台设置项的字段语义（自动生成）；查某个配置键的作用、默认值语义时用。
---

# 设置项总览（自动生成）

> 由 `frontend/admin/src/features/settings/schema.ts` 生成，**不要手改**。
> 改完 schema 跑 `node scripts/gen-kb-settings.mjs`，`gate:tokens` 之外的 `gate:kb` 会校验它是否过期。

## AI 助手

额度按用户消息计，超限降级为关键词搜索不报错；后台助手不限次但单独计成本。

### C 端额度

- 未登录 · 每 IP 每日次数（`assistant.quota.guest.ip_daily`）：未登录按单轮关键词搜索；耗尽后提示
- 登录非会员 · 每账号每日次数（`assistant.quota.user.account_daily`）：与 IP 额度取更严
- 登录非会员 · 每 IP 每日次数（`assistant.quota.user.ip_daily`）：与账号额度取更严
- 会员 · 每账号每日次数（`assistant.quota.member.account_daily`）：默认继承登录非会员，可单独调高
- 会员 · 每 IP 每日次数（`assistant.quota.member.ip_daily`）：与账号额度取更严
- 额度窗口（小时）（`assistant.quota.window_hours`）：默认 24；滑动窗口，不用固定窗口

### 会话与超时

- 单会话保留轮数（`assistant.session.turns`）：默认 20 轮，超出丢最旧
- 单次响应超时（毫秒）（`assistant.response_timeout_ms`）：默认 15000；超时降级关键词搜索

### 相似推荐

- 相似推荐重排（`assistant.rerank.enabled`）：默认关；开启后模型只对候选 ≤N 条打分排序，不生成结果集
- 重排候选上限（`assistant.rerank.max_candidates`）：默认 8；只给片名+分类+简介前 80 字

### 选片策略

- 单轮最多推荐影片数（`assistant.max_cards`）：默认 6；影响 C 端单次回答返回的片卡上限
- 片库未收录时允许大模型推荐（`assistant.allow_unlisted`）：开启后片库搜不到时会输出真实作品推荐与「求片收录」卡片，并沉淀求片榜单
- Web 端默认过滤短剧结果（`assistant.web_shortplay_filter`）：严格按「设置 → 基础 → 短剧分类 id（shortplay_type_id）」判定短剧（请先确保已配好该项）；关：保留并标「仅限 App 观看」；开：Web 端直接过滤短剧。只影响 Web 端，Android 与 iOS 原生端照常可播短剧

### 后台

- 后台助手调用模型（`assistant.admin.model_enabled`）：关掉退化为本地知识库检索；开启后可在 Agent 诊断与知识库模式间切换

### 模型接入

- 模型接口地址（`assistant.llm.base_url`）：必须 https；服务端会拒绝内网、环回与 169.254 地址
- 模型名（`assistant.llm.model`）：供应商侧的模型标识

### 联网搜索

- 启用联网搜索（`assistant.web_search.enabled`）：关闭或未配置时保持纯站内检索；开启后 C 端选片 Agent 可联网查豆瓣高分与新片口碑并自动对比站内收录
- 搜索引擎（`assistant.web_search.provider`）：博查/Tavily/Serper 需配置下方 API Key；自建 SearXNG 需填写下方接口地址
- 搜索接口地址（可选）（`assistant.web_search.base_url`）：SearXNG 必填；其他引擎留空使用官方地址。必须 https，服务端拒绝内网与环回地址

### 埋点

- C 端域名白名单（`assistant.event.origins`）：每行一个；Origin 为空的请求（原生客户端）直接放行

## 站点信息（Web）

只影响 C 端 Web；App 不读这一组。

### 站点基础

- 站点名称（`site_name`）：Web 标题、页脚与页面标题；App 不读
- 站点地址（`site_url`）：只给 Go 的 canonical / robots / sitemap 使用，不显示在页面
- 站点 Logo（`site_logo`）：替换 Web 页头和登录页的整个 Logo；App 用自己的启动图
- 备案号（`site_icp`）：Web 页脚
- 关键词（`site_keywords`）：Web 页面的 meta keywords
- 站点描述（`site_description`）：Web 页面的 meta description

### App 下载（Web 扫码）

- Android 下载链接（可选覆盖）（`app_download_android_url`）：留空时 Web 顶栏二维码自动使用「系统 → 版本下发」最新已发布 Android 下载地址；仅当 Web 扫码需指向独立落地页或外部地址时填写（需 https:// 或 http:// 开头）
- iOS 下载链接（可选覆盖）（`app_download_ios_url`）：留空时 Web 顶栏二维码自动使用「系统 → 版本下发」最新已发布 iOS 下载地址（支持 IPA / OTA / App Store / TestFlight）；仅当 Web 扫码需指向独立落地页或外部地址时填写

## 基础

短剧与过滤分类 App/Web 共用；皮肤仅 Android 生效，其余外观与交互项的端侧差异见各字段说明。

- 短剧分类 id（`shortplay_type_id`）：多个用逗号分隔；同时供首页短剧页与 AI 助手识别短剧（AI 助手严格按此处分类及其子分类判定短剧，不填则不按短剧区分）
- 过滤分类 id（`filter_type_id`）：这些分类本身和它下面的片子都会从片库隐藏：分类列表、筛选、搜索里都看不到（仍可按分类 id 直接取）。多个用逗号分隔。例：填预告分类 id，片库里既没有这个分类、也搜不到预告片，首页「新片预告」模块照常显示
- 短剧搜索分类 id（`shortplay_search_type_id`）
- 短剧顶部 tab 分类 id（`shortplay_tab_type_ids`）：3–6 个，逗号分隔
- 皮肤（1-5）（`app_theme_ui`）：仅 Android 端生效（1-5 切换客户端皮肤）；iOS 固定极简影院风，Web 端（含分享页）固定黑白极简，均不跟随后台皮肤
- 首页「猜你喜欢」列数（2 或 3）（`ui_home_data`）：仅 App（Android / iOS），只控制首页「猜你喜欢」网格；首页编排里的自定义区块按各自的布局（grid2 两列 / grid3 三列 / row 横滑）显示，精选与热度榜为横滑不受影响；Web 使用响应式栅格
- 强制登录（`app_force_login`）：仅 App；Web 只在账户页要求登录
- 进播放页自动播放（`app_detail_autoplay`）：仅 Web 播放页与 Android 详情页生效；iOS 详情页与播放器分离，进入详情不自动播放。关闭后进页先展示待播状态，点播放再起播

## 会员体系

关闭后 App/Web 停止新购与积分兑换；已开通的会员权益保留。

- 会员体系（`member_enabled`）：关闭后 App/Web 不再出现购买入口，播放页隐藏会员解锁
- 会员组 id（购买会员后归入此组）（`vip_group_id`）：填「用户 → 会员组」页的 ID；填 0 会导致核销卡密失败

## 付费墙与试看

App 与 Web 共用；Web 播放页的锁、试看和积分解锁读同一组值。

- 付费墙（`paywall_enabled`）：关掉 = 全部免费，试看与积分都不参与
- 试看分钟数（`trysee_minutes`）：没接 CDN 时只靠客户端到点停播（抓包可绕过）；接了 CDN 才会按这个窗口签短地址
- CDN 试看分钟数（兜底）（`cdn_trysee_minutes`）：上面没配时才用这个值；只与"看多久"有关，不改变由谁来执行
- 单集所需积分（`episode_points`）：付费墙开启时，积分解锁单集默认扣除的分值（填 0 表示暂不开放单集积分解锁）
- 签到积分（`sign_points`）：用户点「每日签到」按钮时立即直领的积分（同时决定客户端「签到可得 X 积分」；填 0 则仅完成签到，改由「用户 → 积分与任务」里的签到任务发分）
- 观看步长奖励（`watch_points`）：按观看时长自动发分时，每满 1 个「观看奖励步长」立即发放的积分（需下方步长 > 0 才生效；填 0 则仅保留「用户 → 积分与任务」里的观看任务）
- 观看奖励步长（秒）（`view_seconds_award_step`）：累计观看每满多少秒自动发放一次上方「观看步长奖励」（例如 1800 秒 = 每看 30 分钟自动发一次；填 0 表示关闭自动按秒发分）
- 分享奖励（`share_points`）：每日首次触发分享时立即直领的积分（填 0 则不直领，仅标记今日已分享，供「用户 → 积分与任务」中的分享任务领取）
- 每元兑换金币（`gold_per_yuan`）：金币提现换算比例，例如填 10 表示 10 金币折算为 1 元
- 最低提现（元）（`withdraw_min_yuan`）：单笔提现申请的最低金额门槛（单位：元）

## CDN 签名

App/Web 播放地址共用服务端签名；Web 拉流同样受有效期约束。

- 启用 CDN（`cdn_enabled`）：关掉则播放地址原样下发，不签名
- 签名模式（`cdn_sign_type`）：tencent = 腾讯云；self = 自建 md5
- CDN 域名（`cdn_domain`）：填了就把地址 host 换过去
- 签名密钥（`cdn_sign_key`）
- 签名失效序号（`cdn_sign_rev`）

## 播放与解析

全局参数 App/Web 共用；单条线路的解析方式在「内容 → 播放器」维护。

- 播放器参数（`player_info`）

## 登录与注册

Web 的 device 映射为扫码；register_modes 同时约束 Web 与服务端注册接口；device_recovery 仅 App。

- 默认登录方式（device/password）（`login_default`）：Web 的 device 对应扫码登录
- 登录方式（`login_modes`）：至少选一项
- 注册方式（`register_modes`）：至少选一项
- 设备恢复（`device_recovery`）
- 短信接口地址（`sms_http_url`）
- 验证码有效期（秒）（`sms_ttl_seconds`）
- 每日短信上限（`sms_daily_limit`）

## 分享与文案

协议、隐私、热搜与详情页三开关 Web 也读；支付提示与分享地址 App/Web 共用。

- 分享地址（`share_url`）
- 支付提示文案（`pay_tip_msg`）
- 支付提示链接（`pay_tip_url`）：Web 会员中心显示为可点击链接
- 用户协议链接（`agreement_url`）：App / 外部跳转地址；Web 页脚优先打开它
- 隐私政策链接（`privacy_url`）：App / 外部跳转地址；Web 页脚优先打开它
- 用户协议正文（Web）（`agreement_content`）：Web 站内协议页显示；App 只读上面的链接
- 隐私政策正文（Web）（`privacy_content`）：Web 站内协议页显示；App 只读上面的链接
- 详情页评论入口（`detail_comment`）：App 详情页与 Web 播放页共用
- 详情页相关推荐（`detail_recommend`）：App 详情页与 Web 详情/播放页共用
- 详情页评分（`detail_score`）：App 详情页与 Web 详情/播放页共用
- 热搜词（`search_hot`）：JSON 数组；Web 顶栏搜索展示

## 广告（App + Web）

Android 支持自建直投与 TradPlus SDK；iOS 与 Web 当前均使用自建素材直投（开屏 / 信息流 / 暂停贴片 / 激励视频 / 横幅），激励视频由服务端会话校验进度。

### 投放设置

- 广告总开关（`ad_enabled`）：关闭后 Android、iOS 与 Web 的所有广告位都不展示
- 广告平台（`ad_platform`）
- 广告同意文案（`ad_consent_text`）：仅 App 首启隐私弹窗；Web 不展示
- SSV 回调密钥（`ad_ssv_secret`）：仅 App 激励视频服务端回调使用

### 开屏

- 广告位 id（`ad_slot_splash`）：Web 用下面的素材渲染开屏，位 id 只用于 App 广告平台
- 开屏图（`ad_splash_image`）
- 标题（`ad_splash_title`）
- 跳转地址（`ad_splash_url`）
- 展示秒数（`ad_splash_seconds`）：Web 关闭按钮的倒计时；0 按 3 秒处理

### 信息流

- 广告位 id（`ad_slot_feed`）：Web 插入首页内容流；位 id 只用于 App 广告平台
- 配图（`ad_feed_image`）
- 标题（`ad_feed_title`）
- 副标题（`ad_feed_subtitle`）
- 跳转地址（`ad_feed_url`）
- 展示秒数（`ad_feed_seconds`）：仅 App；Web 信息流卡片常驻，不按秒消失
- 插入间隔（条）（`ad_feed_interval`）：每 N 条内容插一条；0 = Web 不插入

### 暂停贴片

- 广告位 id（`ad_slot_pause`）：Web 在播放器暂停时展示；位 id 只用于 App
- 贴片图（`ad_pause_image`）
- 标题（`ad_pause_title`）
- 跳转地址（`ad_pause_url`）
- 最短展示秒数（`ad_pause_seconds`）：Web 关闭按钮的倒计时；0 按 3 秒处理

### 激励视频

- 广告位 id（`ad_slot_reward`）：Web 用视频/封面图走激励解锁；位 id 只用于 App
- 视频地址（`ad_reward_video`）：Web 优先播放该视频；留空时用封面图倒计时
- 封面图（`ad_reward_image`）
- 标题（`ad_reward_title`）
- 跳转地址（`ad_reward_url`）
- 观看秒数（`ad_reward_seconds`）：服务端按此校验；Web 也按它倒计时

### 横幅

- 广告位 id（`ad_slot_banner`）：Web 展示在页脚上方；位 id 只用于 App
- 横幅图（`ad_banner_image`）
- 标题（`ad_banner_title`）
- 跳转地址（`ad_banner_url`）

## 广告平台（TradPlus，仅 Android）

仅 Android 聚合 SDK；iOS 与 Web 不加载 TradPlus（iOS 广告请使用上方「广告（App + Web）」自建直投素材）。

- App ID（`tradplus_app_id`）
- 开屏位 id（`tradplus_splash`）
- 信息流位 id（`tradplus_feed`）
- 暂停位 id（`tradplus_pause`）
- 横幅位 id（`tradplus_banner`）
- 激励位 id（`tradplus_reward`）

## 采集

后台采集任务专用，不影响 App/Web 前台展示。

- 采集 UA（留空用浏览器 UA）（`collect_user_agent`）
- 单次超时（秒）（`collect_timeout_seconds`）
- 并发数（1–8）（`collect_concurrency`）
