# Starveil Web（C 端）实施方案

> 状态：P0–P2 已落地（C 端路由、播放、弹幕/评论、后台迁移、Web 广告位完成）
> 范围：浏览器端 C 端。除扫码登录的 `v1.auth/qrCreate` / `qrPoll` 外，不新增接口，其余复用 `docs/api-endpoints.md` 的 `/api/` 契约。
> 对照物：Android 客户端 `feature/*` + 后台 `admin/` 的首页编排。

---

## 0. 结论先行

- **功能**：与 Android 端对齐（浏览、搜索、筛选、详情、播放、短剧、榜单、专题、直播、账号、收藏、历史、积分、会员、支付、卡密、提现、评论、弹幕、留言、消息），差异只在表现层与少数平台能力（见 §8）。
- **结构**：一个 package、一个 `package.json`、一个 dist。C 端在根路径；后台是同包内的第二个 Vite 入口，产物落在 `dist/admin/`，由 nginx 挂在 `/admin/`。一次 `npm ci`、一次 `npm run build` 同时产出两边。
- **技术栈**：React 19 + Vite + TypeScript + Tailwind 4 + TanStack Router/Query（与 `admin/` 同一套，团队只有一种写法）。
- **公开页 SSR**：`/vod/{id}`、`/sitemap.xml`、`/robots.txt` 已由 Go 提供；SPA 只做交互页。见 §7。
- **不做**：离线下载、投屏、推送、设备登录、广告平台 SSV 的前端部分、同步观影（`feature/watchparty` 只剩构建产物，源码不在仓库）。
- **广告位**：Web 已接后台同一组 `ad_*` 配置：开屏、首页信息流、页脚横幅、播放器暂停贴片、激励视频解锁；激励视频走 `v1.ad/session|progress|complete`，不接 TradPlus SDK。

### 后台与 C 端的关系

后台和 C 端在同一个 package（`starveil-server/frontend/`）：共享 `package.json`、依赖树、
锁文件与构建命令，但保留独立的 `index.html`、路由与设计令牌。这样做而不是并成一条 SPA 路由，
是因为后台 16k 行运营代码不该进 C 端的 chunk，两套设计令牌也不该在同一份 CSS 里互相覆盖。

线上是否挂 `/admin/` 由 nginx 决定；`WITH_ADMIN=0` 只删产物目录，不改变构建方式。

### 当前进度（2026-11-22）

- `starveil-server/frontend/`：Vite + React 19 + TanStack Router/Query + Tailwind 4。
- 路由：`/`（`home_modules` 顺序）、`/search`、`/filter`、`/type/:id`、`/rank`、`/shortplay`、`/shortplay/:id`、`/topic`、`/topic/:id`、`/live`、`/login`、`/register`、`/findpass`、`/me`、`/me/favs`、`/me/history`、`/me/points`、`/me/vip`、`/me/orders`、`/me/card`、`/me/withdraw`、`/me/messages`、`/me/feedback`、`/terms`、`/about`；`/vod/*` 由 Go SSR（SEO）。
- 播放：`/watch/:vod/:sid/:nid` 在 SPA 内完成（`playUrl` → hls.js / 原生 video），含试看到点、单集积分解锁、断点续播、15 秒进度回写与 `viewSeconds` 增量上报。`/play/:vod/:sid/:nid` 仍是匿名分享页（解析线路在这里播），页面上有跳 `/watch` 的入口。
- 广告：开屏、首页信息流、页脚横幅、暂停贴片、激励视频解锁；统一读 `startup.ads`，素材与秒数在后台设置页维护。
  - 自投激励没有第三方 SSV：服务端按 `required_sec + progress 心跳 + started_at` 复核，能挡住直接调 `complete`，但不能证明用户真的看了画面；要不可伪造必须接广告平台 SSV。
- 互动：弹幕（轮询、canvas 上屏、发送待审）、评论（分页、发表待审）都在 `/watch` 页内。
- 观测：`shared/api/telemetry.ts` 上报错误与 LCP/CLS/INP/TTFB；端点由构建期 `VITE_TELEMETRY_URL` 注入，未配置时完全静默。
- 闸门：typecheck、oxlint、令牌、文件规模、依赖方向、单测；CI 的 `web` job 追加 Playwright E2E（5 条，跑在 dist 上）。
- 部署：`deploy.sh` 一次构建产出 `dist/` 与 `dist/admin/`；`WITH_ADMIN=0` 在上传后移除 `dist/admin`，nginx 的 ADMIN 段标注了整段删除。C 端仍走根路径 `try_files` 回退与 `/assets/` 长缓存。
- 对外功能已覆盖 web-plan 的 P0–P2 路由，播放/弹幕/评论不再依赖 App。

---

## 1. 事实基线（来自现有代码，不是设想）

| 项 | 事实 |
|---|---|
| 接口前缀 | `/api/`，形态 `v1.<domain>/<action>`，方法大小写不敏感；未注册 action 返回 `9001` + HTTP 404 |
| 请求编码 | GET 用 query；POST 用 **`application/x-www-form-urlencoded`**（Retrofit `@FormUrlEncoded`），不是 JSON |
| 响应壳 | `{code,msg,data}`，`code == 200` 成功 |
| 签名参数 | `apikey` / `keytime` 由客户端拦截器统一拼上；**后端不校验，不得当作安全机制** |
| C 端登录态 | 3 个 cookie：`user_check` / `user_name` / `user_id`（`Path=/`，`SameSite=Lax`，非 HttpOnly）；服务端重算 `user_check` 校验 |
| 登出 | 服务端已实现 `v1.auth/logout`（`auth_sms.go`），已写入 `docs/api-endpoints.md`；Android 未接，web 可直接用 |
| CORS | 后端不开 CORS。web 必须与接口同源，本方案满足 |
| 后台鉴权 | `/admin/api/`，独立 session cookie + CSRF 双提交，与 C 端完全隔离 |
| 播放页 | 已有 `/play/{vod}/{sid}/{nid}` + `/play-static/`，但它是**无登录态分享页**：锁定集提示去 App，JSON 解析线路不支持 web |
| 直播 | `v1.zhibo` 返回 `url` 直出播放地址，不做线路解析 |
| 首页模块 | `v1.main/startup` 的 `home_modules`，取值 `banner / featured / links / blocks / continue / topic / live / hot / guess` |
| 设计令牌 | `core/designsystem/.../token/`（Palette / Spacing / AppShape / Motion / StarveilExtraColors） |

---

## 2. 目录结构

完整结构、依赖闸门、性能预算、测试矩阵与发布标准见
[web-architecture.md](./web-architecture.md)。这里只保留骨架：

```
starveil-server/frontend/      # 唯一前端包
  src/                         # C 端入口
    app/                       # App、Provider、router、queryClient
    routes/web/                # C 端路由声明（薄）
    features/                  # C 端业务模块，按领域切
    shared/                    # api、ui、layout、lib、styles、theme
  admin/                       # 后台第二个 Vite 入口
    index.html
    src/
      main.tsx
      router.tsx
      components/              # shell / ui / charts
      features/                # 后台业务模块
      lib/                     # api、errors、theme、hooks
      styles/                  # 后台自己的 tokens
  scripts/                     # 文件规模 / 依赖方向 / 令牌闸门
  e2e/                         # Playwright
```

硬约束：

- C 端依赖单向：`app → routes → features → shared`；`features/x` 只通过自己的 `api.ts` 对外，跨 feature 复用先下沉 `shared`。
- 后台是同一个 package 的第二个入口（`admin/src/`），与 C 端互不 import。
- `shared/api` 是 C 端唯一允许封装 `fetch` 的地方；页面禁止裸 `fetch`。
- `tokens.css` 手工维护，`check-tokens.mjs` 只做闸门（除 tokens.css 外禁止颜色字面量）。
- 不新增第二个 UI 框架、第二个请求库、第二套鉴权 Provider。
- 文件超过 450 行先判断拆不拆；不拆必须登记 `config/file-size-exemptions.json`，
  规则见 [web-architecture.md §10](./web-architecture.md#10-文件规模先判断再拆或豁免)。

---

## 3. 路由与页面清单

| 阶段 | 路由 | 页面 | 主要接口 |
|---|---|---|---|
| P0 | `/` | 首页（按 `home_modules` 顺序渲染） | `v1.main/startup`、`banner`、`links`、`category`、`featured`、`hot`、`guess`；登录后 `videoProgressList` |
| P0 | `/search` | 搜索 | `v1.vod`（`wd`） |
| P0 | `/filter`、`/type/:id` | 筛选 / 分类列表 | `v1.vod`（`type/class/area/year/lang/by/type_ids`）、`v1.vod/types` |
| P0 | `/vod/:id` | 详情（简介、线路、选集、推荐、评论） | `v1.vod/detail`、`v1.comment`、`v1.user/checkVodTrySee` |
| P0 | `/rank` | 榜单 | `v1.vod/vodPhbAll`、`v1.vod/vodphb` |
| P1 | `/watch/:vod/:sid/:nid` | 站内播放（登录态、试看、解锁、弹幕、评论） | `v1.vod/playUrl`、`v1.shortPlay/unlock`、`v1.user/checkVodTrySee`、`v1.vod/videoProgress`、`v1.user/viewSeconds`、`v1.danmu`、`v1.comment` |
| P1 | `/play/:vod/:sid/:nid` | 匿名分享页（Go SSR；解析线路的 iframe 在这里） | 同上（只读判定） |
| P1 | `/shortplay`、`/shortplay/:id` | 短剧海报墙 / 竖屏播放 | `v1.main/startup`（分类树）、`v1.vod` |
| P1 | `/topic`、`/topic/:id` | 专题 | `v1.topic/topicList`、`topicDetail` |
| P1 | `/live` | 直播 | `v1.zhibo` |
| P2 | `/login` `/register` `/findpass` | 账号 | `v1.auth/login`、`register`、`registerSms`、`findpass`、`findpasssms`、`logout` |
| P2 | `/me` | 个人中心 | `v1.user/detail`、`v1.user/index` |
| P2 | `/me/favs`、`/me/history` | 收藏 / 历史 | `favs`、`ulog`、`videoProgressList` |
| P2 | `/me/points` | 积分 / 签到 / 任务 | `sign`、`task`、`shareInfo`、`shareScore` |
| P2 | `/me/vip`、`/me/orders` | 会员 / 订单 | `groups`、`order`（GET/POST）、`redeemPlan`、`payTip` |
| P2 | `/me/card`、`/me/withdraw` | 卡密 / 提现 | `buy`、`goldTip`、`goldWithdrawApply`、`upload/withdraw` |
| P2 | `/me/messages`、`/me/feedback` | 消息 / 留言 | `main/messages`、`messageRead`、`gbook` |
| P2 | `/about`、`/terms` | 关于 / 协议 / 免责声明 | 静态 |

后台与 C 端同一个 package：`starveil-server/frontend/admin/`（第二个 Vite 入口，产物 `dist/admin/`），线上可不挂 `/admin/`（`WITH_ADMIN=0`）。

---

## 4. 数据层

1. **请求封装**（`lib/api/client.ts`）
   - `fetch` + `credentials: 'same-origin'`；`POST` 用 `URLSearchParams`，`Content-Type: application/x-www-form-urlencoded`。
   - 统一解包 `{code,msg,data}`：`code !== 200` 抛 `ApiError{code,msg}`；`401` 触发登录跳转，其它错误只做 toast，不吞。
   - `apikey/keytime` 与客户端一致地拼在 query 上（注释写明"后端不校验"）。
2. **查询缓存**：TanStack Query。首页/分类/详情 `staleTime` 5 分钟；用户态（收藏、积分、订单）`staleTime: 0`，`refetchOnWindowFocus: true`。
3. **类型**：`packages/api-types` 手写 TS，一个 Go DTO 对应一个文件；每个类型附一个真实响应 fixture，CI 里做一次"结构快照"比对，防止后端改字段前端静默崩。
4. **契约坑**（客户端注释里已有）：
   - `v1.vod` 一个路由四种语义（列表 / 筛选 / 搜索 / 短剧分类），参数错一个会静默返回全量；
   - `v1.user/order`、`v1.user/sign`、`v1.user/task` 都是 GET/POST 同路径；
   - `v1.vod/vodphb` 没有 `total`，不能按分页壳解析；
   - `v1.auth/findpass` 是 **GET 带密码**（历史契约），web 端要避免把它写进访问日志/Referer。

---

## 5. 关键流程

### 5.1 登录与会话

- 登录成功即写 cookie，**不需要把 token 存 localStorage**。
- 路由守卫：`/me/*` 与写操作前检查 `v1.user/detail`；401 跳 `/login?returnTo=`。
- 登出调用 `POST v1.auth/logout`（服务端已实现，清 cookie 并轮换会话盐），成功后清本地 Query 缓存。
- 不做 `deviceLogin`：网页会话不占设备位。

### 5.2 播放

- **M2 首版**：站内播放器（hls.js 按需加载 + 原生 controls），起播前调 `GET v1.vod/playUrl?vod_id&sid&nid` 取地址。**优先用 `playUrl`**：详情里的 `url` 在无试看窗口时是空的，有窗口时也只是按窗口签好的短地址，且不带 `try_see_seconds` 元数据。
- `/play/{vod}/{sid}/{nid}` 只做分享页/SEO 入口：它没有登录态，锁定集在页面上给"去网页播放"入口（`/watch/...`），由站内页完成登录与解锁；JSON 解析线路不支持 web。
- 试看与付费：`checkVodTrySee` 下发 `try_see_seconds` 与 `can_vip/can_points/can_ad/points_price`，按钮按能力位渲染；单集解锁走 `POST v1.shortPlay/unlock`（`buypopedom` 已下线，调了必 400）。
- 地址过期：CDN 签名地址 403 是正常路径（试看窗口到点），捕获后重新拉一次 `playUrl`，不要弹"播放失败"。
- 进度上报：每 15 秒或暂停/切集时 `POST v1.vod/videoProgress`；`v1.user/viewSeconds` 传**增量**秒数。
- 风险：部分源站 m3u8 会校验 UA/Referer/CORS。先跑一轮真实源验证；确实被拦的，只能走服务端代理（新增后端能力，单独立项，不在本方案内）。

### 5.3 弹幕

- 拉取：`v1.danmu?vod_id&sid&nid&after_id` 轮询（播放中 10s 一次，暂停停）；`pending` 的只显示"待审核"提示，不上屏。
- 发送：`v1.danmu/add`，`client_msg_id` 用 `crypto.randomUUID()`，同一 id 重试不会重复入库。
- 渲染：canvas，不许把文本塞进 `innerHTML`。

### 5.4 支付

- 下单 `POST v1.user/order` → 拿到支付信息；H5 支付页 `v1.user/pay` 新标签打开（系统浏览器语义）。
- 轮询 `GET v1.user/order?order_code=`，`order_status=1` 后刷新会员态与订单列表。
- 卡密 `POST v1.user/buy` 默认只带 `card_no`（单码）；历史两段卡用 `卡号-密码` 拆分后带 `card_pwd`；订单列表用 `v1.user/orderList`，积分兑换 `redeemPlan`，提现 `goldWithdrawApply` + `upload/withdraw`（收款码）。
- 幂等：同一次点击只发一个下单请求（按钮 loading + 服务端已有 429 频控）。

### 5.5 首页编排

- 顺序完全由 `startup.home_modules` 决定；未知模块直接跳过并上报一次（便于后台加了新模块、web 没跟上时发现）。
- 9 个模块 web 全部可渲染；差异只在布局（§6.3）。

---

## 6. 设计系统与后台联动

### 6.1 令牌

- 从 `core/designsystem/.../token/` 生成 `packages/tokens/tokens.css`（CSS 变量）+ `tokens.ts`（数值）。
- web 只用语义变量（`--color-primary` 等），页面里禁止出现十六进制色值；CI 加一条 grep 规则，和 Android 的 `NoHardcodedColor` 对齐。
- 字体、圆角、动效时长同样走变量。

### 6.2 后台预览

- `ComposePage` 的预览区加"药丸"分段控件：`Android | Web`，状态存 `localStorage`，**不进表单、不进 API**。
- `PhonePreview` 与新增的 `WebPreview` 共享同一份 `PreviewProps`（banners / links / blocks / featured / hot / guess / modules）。
- 模块能力表：9 个模块 web 全支持，因此不需要"灰显不支持模块"的逻辑；若后续新增 App 专属模块，在表里标 `platforms: ['android']`，web 预览灰显并提示。
- **M5 起**：`WebPreview` 改成 iframe 真实页面（`<ADMIN_BASE>` 同源，带一次性 draft token），避免预览与线上各写一套布局导致长期说谎。

### 6.3 布局差异（这是唯一需要"两套"的地方）

| 元素 | Android | Web |
|---|---|---|
| 导航 | 底部 dock | 顶部导航 + 页脚 |
| 栅格 | 3 列海报 | 响应式：≥1280 6 列、≥768 4 列、<768 3 列 |
| 轮播 | 整宽 16:9 | 最大宽度 1440 容器内 21:9，移动端 16:9 |
| 短剧 | 竖屏全屏 + 上下滑 | 居中手机画幅 + `scroll-snap` + 键盘上下键 |
| 直播 | 全屏播放器 | 左播放器 + 右频道列表 |

---

## 7. SEO

公开内容页必须 SSR，账号与交互页才用 SPA。

已落到 Go 侧（`internal/transport/handlers/seo.go` + `internal/web/vodpage`）：

1. `/vod/{id}`：服务端渲染详情页，含 `<title>`、`description`、canonical、OG、海报、线路与选集；不输出付费墙地址。
2. `/sitemap.xml`：从 `vod` 表分页生成，带 10 分钟内存缓存；站点地址优先取后台 `site_url`。
3. `/robots.txt`：允许公开页，禁止后台/接口/个人中心；带 sitemap 绝对地址。
4. SPA 只负责 `/`、`/search`、`/me/*` 等交互页；`/vod/*` 与 `/play/*` 由 Go 命中，不在 SPA 注册。
5. 真需要整站 SSR 时再评估 Next——那会多一个 Node 进程，属于"新增服务"，单独立项。

---

## 8. 平台能力矩阵（web 与 App 的真实差异）

| 能力 | Web 方案 | 说明 |
|---|---|---|
| 播放内核 | hls.js | App 的 ExoPlayer/自研内核不复用 |
| 支付 | H5 跳转 + 轮询 | 回调逻辑同一套 |
| 登录 | 账号密码 / 扫码 / 手机号注册 | 后台 `login_modes` 的 device 映射为扫码；`register_modes` 控制账号/手机号注册 |
| 推送 | 无（首版）；后续可 Web Push | 依赖 Service Worker，另立项 |
| 更新 / 开屏 | 开屏广告 | 后台 `sdk_startup` 素材按 session 展示一次 |
| 深链 | URL 路由 | 分享链接直接指向详情/播放页 |
| 广告解锁 | 支持 | 后台直投素材；`v1.ad/session` → `progress` → `complete`，不走移动端 SSV |
| 广告位 | 开屏 / 信息流 / 页脚横幅 / 暂停贴片 / 激励视频 | 全部来自 `startup.ads`；`ad_enabled=0` 时整组隐藏 |
| 缓存 | HTTP + Query 缓存 | 不承诺离线 |

---

## 9. 安全

| 面 | 要求 |
|---|---|
| XSS | 评论/弹幕/留言一律按文本渲染；禁用 `dangerouslySetInnerHTML`；CSP `script-src 'self'` |
| Cookie | 复用现有 `SameSite=Lax` 会话；不新增 token 存储 |
| CORS | 不启用；web 与 API 同源 |
| 后台路径 | 构建期注入 `<ADMIN_BASE>`；单 dist 下路径可见，不作为安全边界，安全靠认证 |
| 后台鉴权 | 补 `Origin` / `Sec-Fetch-Site` 校验；CSRF 仍是双提交 |
| 上传 | 修 `/uploads/`、`/upload/` 的 nginx alias（当前绕过 `withdraw/` 归属校验） |
| 限流 | nginx 对登录/短信接口加 `limit_req`，与 Go 内 15 分钟锁定叠加 |
| 外链 | `rel="noopener noreferrer"`；播放页外链白名单 |

---

## 10. 性能预算

- 首屏 JS（不含播放器 chunk）≤ 200 KB gzip；路由级 `import()`。
- LCP ≤ 2.5s（4G 中端机）；海报统一 WebP/AVIF，按需生成 2～3 档宽度。
- 图片 `loading="lazy"` + 固定宽高比，禁止布局抖动。
- 播放页 hls.js 单独 chunk，进入播放路由才加载。
- 监控 Web Vitals，超预算在 CI 里告警（首版人工看）。

---

## 11. 可观测性

- 全局错误边界 + `window.onerror` / `unhandledrejection` 上报。
- 接口错误按 `code` 归类计数（9001 说明前后端契约漂移，必须告警）。
- 关键转化埋点：详情→播放、下单→支付成功、注册→登录。

---

## 12. 里程碑

| 阶段 | 内容 | 出口标准 | 估时（1 人） |
|---|---|---|---|
| M0 | workspace、Vite、路由、API client、令牌生成、CI | 首页壳 + 登录态判断可跑；CI 绿 | 3–5 人日 |
| M1 | 首页、搜索、筛选、分类、详情、榜单 | 全部只读页面对齐 Android；契约 fixture 全绿 | 5–8 |
| M2 | 播放（`/watch`）、进度、弹幕 | 真实源播放通过；进度与弹幕回写正确 | 5–8 |
| M3 | 账号、收藏、历史、积分、会员、支付、卡密、提现 | 支付闭环（测试商户）；订单轮询幂等 | 8–12 |
| M4 | 短剧、专题、直播、评论、留言、消息 | 功能对齐清单 100% | 5–8 |
| M5 | 后台并入同一 package（`admin/` 第二入口） | 一次 `npm ci` + 一次 `build` 产出 `dist/` 与 `dist/admin/`；两套路由/令牌互不污染 | 完成 |
| M6 | 性能、SEO、CSP、nginx、上线 | Lighthouse ≥ 90；smoke 全绿；回滚演练通过 | 3–5 |

合计约 **32–51 人日**，不含真实源联调被卡的时间。

---

## 13. 验收与测试

- **契约**：每个 DTO 一份真实响应 fixture；字段缺失/类型变化直接测试失败。
- **E2E（Playwright）**：首页加载、搜索→详情→播放、登录→收藏→取消、下单→轮询、弹幕发送。
- **视觉**：关键页面截图对比（至少 375 / 768 / 1440 三档）。
- **部署**：沿用 `scripts/deploy.sh`，一次构建一个 dist；`/` 与 `<ADMIN_BASE>` 返回 200，接口前缀与 cookie Path 一致。

---

## 14. 风险清单

| 风险 | 影响 | 应对 |
|---|---|---|
| m3u8 源站校验 UA/Referer/CORS | 播放黑屏 | 先做真实源验证；被拦的源走服务端代理，单独立项 |
| 契约文档落后于实现（如 `logout`） | web 少能力或调错 | 以 Go handler 为准，补文档；每次联调后回写 |
| `v1.vod` 参数语义多 | 静默返回全量，运营看不出来 | 每个参数一个单测 + fixture |
| 支付回调延迟 | 用户付了没到账 | 轮询 + "已支付待刷新"提示；服务端主动查单已有 |
| 后台预览与线上漂移 | 运营编排效果与用户所见不符 | 不适用：C 端不内置后台预览，以后台实际下发为准 |
| 单实例后端重启 | 轮询/播放中断 | 前端重试与断流提示；部署避开高峰 |
| 图片体积 | 移动端 LCP 差 | 多档尺寸 + CDN 缓存 |

---

## 15. 开工前需要确认的三件事

1. `<ADMIN_BASE>` 的具体值由谁定、多久可能变（决定构建期注入还是运行期注入）。
2. 是否接受"详情/播放页由 Go 渲染"作为 SEO 方案（否则要提前评估 Next）。
3. 推送是否要做（广告解锁已落地：Web 用后台直投素材 + 服务端三段会话，不走 SSV）。

---

## 16. UI 风格与视觉规范（C 端）

### 16.1 方向

**借 Netflix 的语法，不借 Netflix 的皮。** 具体是：深色影院底 + 大图 billboard + 横向 rail + 悬停卡片 + 极简 chrome；颜色、圆角、字号全部走现有令牌（`core/designsystem/.../token/`），主色仍是品牌青 `#25CEE8`，不用 Netflix 红。

理由：Android 端已经是这套令牌；C 端另起一套"奈飞红 + 纯黑"会让同一个产品在两个端看起来像两家公司。Netflix 值得抄的从来不是色值，是**信息密度、图片处理、动效克制**。

### 16.2 色彩（全部来自 Palette，不新增）

| 用途 | 令牌 | 值 |
|---|---|---|
| 页面底 | `Ink950` | `#252525` |
| 卡片 / 面板 | `Ink800` | `#2C2C2C` |
| 浮层 / 菜单 | `Ink700` | `#2E2E2E` |
| 正文 / 次要 / 三级 | `White90` / `White70` / `White50` | `#E9E9EE` / `#B9BAC2` / `#9A9BA4` |
| 主操作、强调 | `Aqua500` | `#25CEE8` |
| 主色高亮态 | `Aqua200` | `#9BE8F5` |
| 会员 / 付费标识 | `Gold400` | `#E0B354` |
| 错误 / 下架 | `Coral500` | `#FF4159` |
| 压在图片上的玻璃底 | `White24` | `rgba(255,255,255,.24)` |

硬规则与 Android 一致：页面里禁止十六进制色值，只用 CSS 变量；CI 加 grep 拦截。

### 16.3 版式与栅格

- 内容最大宽 1600，正文容器 1440；左右留白 24 / 32 / 48（移动 / 平板 / 桌面）。
- 基准栅格 4px（对应 `Spacing`）；常用档 `8 / 12 / 16 / 24 / 32`。
- 断点：`<768`、`768–1279`、`≥1280`。
- Rail 一屏可见卡片数：桌面 6.5、平板 4.5、手机 2.5（露出半张卡提示可横滑）。

### 16.4 组件

| 组件 | 规范 |
|---|---|
| 顶部导航 | 首屏透明压在大图上；滚动 80px 后切 `Ink950/85%` + 1px 底部描边；搜索框点击展开 |
| Hero | 高 64vh，最小 480、最大 720；底部 60% 渐变到页面底；标题 48/32（桌面/移动），一行类型/年份/评分；主 CTA「播放」为实心青，次 CTA「收藏」为描边；**不自动轮播** |
| Rail | 标题 20px/600；左右箭头 40px 圆形，hover 才出现（触屏常显）；`scroll-snap-type: x mandatory`；隐藏滚动条 |
| 海报卡 | 2:3，圆角 12（`AppShape.medium`）；hover `scale(1.04)` + 160ms + 信息浮层（片名/年份/评分/播放按钮）；键盘 focus 同样触发 |
| 详情页 | 顶部 40vh 模糊剧照压暗；海报 240px + 元信息 + 简介；播放源/选集为按钮网格（桌面 8 列 / 平板 6 / 手机 4）；底部 tab：选集 / 评论 / 相关推荐；移动端底部吸一条「继续观看第 N 集」 |
| 播放器 | 控制条 3s 自动隐藏；`←/→` ±10s、空格暂停、`F` 全屏、`M` 静音；双击画面全屏；右上角选集抽屉；进度条 hover 显示时间（缩略图留到二期） |
| 弹幕层 | canvas 覆盖，字号 24、描边 1px；开关和透明度在控制条里 |
| 空态/错误 | 一句话 + 一个动作（重试 / 去登录），不放大插画 |
| 加载 | 骨架屏与卡片同尺寸，禁止 spinner 铺满整页 |

### 16.5 动效

- 时长只有三档：`120ms`（hover 反馈）、`160ms`（卡片/浮层）、`240ms`（页面过渡）。
- 缓动 `cubic-bezier(.2,0,0,1)`；不做视差、不做自动播放预告片。
- `prefers-reduced-motion: reduce` 时全部退化为直接切换。

### 16.6 移动端

- 底部导航 4 项：首页 / 短剧 / 榜单 / 我的；搜索放在顶栏。
- 安全区：`env(safe-area-inset-bottom)`；播放器横屏时进入全屏 API。
- 短剧竖屏：`scroll-snap-type: y mandatory`，一屏一集，上下滑切换。

### 16.7 无障碍

- 正文对比度 ≥ 4.5:1（`White50` 在 `#252525` 上刚好达标，不要再用更暗的灰）。
- `:focus-visible` 2px 青色描边，禁止 `outline: none`。
- 所有海报 `alt` 用片名；播放器快捷键有等价按钮。

### 16.8 参考方法（不扒代码）

Netflix 登录后的页面是客户端渲染 + 类名哈希 + 持续 A/B，扒下来的 DOM/CSS 既不可读也不稳定；字体（Netflix Sans）、Logo、海报、剧照都有版权，直接复用会有商标与著作权风险。**不要抓取，也不需要账号。**

合法且够用的参考：

1. 未登录可见的 `netflix.com` 首页、登录页、帮助中心（版式与动效）；
2. 官方预告片/品牌素材页（大图构图、压暗处理）；
3. YouTube 上的 UI 录屏与评测、公开的 design teardown、Dribbble/Behance 上的概念稿（只看结构）；
4. 你自己的 Android 端截图——首页模块序列、卡片比例、信息层级已经定好了，web 只是换个容器。

执行方式：收集 15–20 张参考图 → 只提炼三件事（**栅格密度、悬停反馈、标题与元信息的层级**）→ 用 16.2 的令牌重画 → 在页面与 Playwright 截图里做视觉验收。整个过程不引入任何 Netflix 资源文件。

### 16.9 明确不做

- 悬停自动播放预告片（带宽与版权都不划算，首版只放静图 + 信息层）；
- 首页算法推荐流（现有 `home_modules` 是运营编排，不要改成无限流）；
- 模仿 Netflix 的 Logo、红色主调、字体；
- 复杂的 3D/视差滚动。

---

## 17. 客户端 / 后台对接事实（web 实施依据）

完整研究见 [client-server-map.md](./client-server-map.md)。这里只列会改变 web 实现的结论。

1. **播放优先走 `v1.vod/playUrl`**。付费墙开启时详情里未解锁集 `locked=true`：没配试看窗口则 `url` 为空，配了则是按窗口签名的短地址；`playUrl` 是单集的唯一权威口径，还带 `try_see_seconds`/`points_price`。`gate_degraded=true` 表示服务端判定故障（不是没买），应自动重拉一次详情。
2. **付费按钮按能力位渲染**：`checkVodTrySee` 的 `can_vip / can_points / can_ad / points_price`，且只对需解锁的集下发。不要用 `member_enabled` 或全局设置自行推断。
3. **单集解锁只有 `v1.shortPlay/unlock`**（`vod_id` + `episode_index`）。旧的 `v1.user/buypopedom` 已下线，调了必 400；方案旧版里写的 `buypopedom` 已更正。
4. **登出用 `POST v1.auth/logout`**：服务端清 cookie 并轮换会话盐；契约文档缺失，但接口可用。
5. **启动配置是唯一业务开关来源**：皮肤、`home_modules`、`bottom_tabs`、登录方式、短剧分类、支付渠道、广告位、详情页三区块都在 `v1.main/startup`。客户端有进程内缓存，web 应在每次冷启动/登录态变化后重取。
6. **`v1.vod` 一个路由四种语义**：分类/筛选/搜索/短剧分类，参数错一个会静默返回全量。每个参数都要有契约测试。
7. **假开关已清理**：`session_secret`、`register_require_sms`、`device_recovery_salt`、`ad_sdk_appid` 已从后台表单移除；广告点击地址/副标题、TradPlus、隐私文案已接线。六个客户端不消费的旧启动字段（`app_cc_fd_jc` 等）已从响应与 `setting` 表删除（迁移 0066）。web 不再读这些已删除键；`ad_*` 由 Web 广告组件消费，TradPlus 仅 App。
8. **站点信息**：`GET v1.main/site` 下发 URL/Logo/备案/关键词/描述；站点名同时随 `startup.name` 下发。web 页头、页脚、`<meta>` 与 SEO 直接使用这些字段。
9. **两处 App 侧契约断裂已修复**：`v1.ad/session` 显式带 `slot`（服务端兼容空值）；`v1.user/buy` 回归单码，`card_no` 即卡密，历史两段卡用分隔符拆分。web 按这个契约实现。
10. **web 不做 `v1.main/version`**：那是 App 安装包更新接口（`force`/`sha256`/https 下载地址），web 的"版本"是发布 sha。

### 17.1 开工前需要补的后端改动

| 改动 | 原因 | 状态 |
|---|---|---|
| `GET v1.main/site` | web 读站点 Logo/备案/SEO 关键词/描述 | ✅ 2026-11-20 |
| 后台卡密页恢复单码 | 生成器 16 位 Base32，列表只展示一个卡密 | ✅ 2026-11-20 |
| SEO 入口 | `/vod/{id}`、`/sitemap.xml`、`/robots.txt` 由 Go 渲染 | ✅ 2026-11-20 |
| `ADMIN_BASE` | Go 接口/cookie、admin base、nginx 同源可配 | ✅ 2026-11-20 |
| 修 `v1.ad/session` 的 `slot` | Android 广告解锁恒 400 | ✅ 2026-11-20 |
| 修 `v1.user/buy` 的 `card_no` | 单码模型 + 历史两段兼容 | ✅ 2026-11-20 |
| Web 广告位与设置接线 | 开屏/信息流/横幅/暂停/激励视频；Logo/SEO/详情区块/协议/热搜/登录注册方式 | ✅ 2026-11-22 |
| `docs/api-endpoints.md` 补 10 个 action | 契约漂移 | ✅ 2026-11-20 |

### 17.2 web 联调的最小闭环

首页 → 搜索/筛选 → 详情 → `playUrl` 起播 → 进度回写 → 试看到期 403 重取 → 登录 → 收藏 → 下单 → 轮询查单 → 会员态刷新 → 登出。每一步都能在上表里找到对应接口与后台控制点；验收清单见 `client-server-map.md` §9。
