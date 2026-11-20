# Starveil Web

C 端（`/`）与运营后台（`/admin/`）在同一个 package：一份 `package.json`、一次
`npm ci`、一次 `npm run build`，产物是 `dist/`（C 端）与 `dist/admin/`（后台）。
后台源码在 `admin/`，保留自己的 `index.html`、路由与设计令牌。

## 开发

```bash
npm ci
npm run dev          # C 端 http://localhost:5173
npm run dev:admin    # 后台 http://localhost:5174/admin/
```

开发环境把 `/api` 代理到 `http://127.0.0.1:8080`；换后端：

```bash
VITE_PROXY_TARGET=http://127.0.0.1:18080 npm run dev
```

生产同源，不把后端地址编译进产物。

## 闸门

```bash
npm run gate       # typecheck + oxlint + 令牌 + 文件规模 + 依赖方向 + 单测（C 端与后台都跑）
npm run build      # 两个入口：dist/ 与 dist/admin/
```

- 令牌：颜色/像素字面量只允许在 `src/shared/styles/tokens.css`。
- 依赖方向：`shared` 不依赖上层；`features/x` 不直接依赖 `features/y`。
- 文件规模：400 目标、450 触发判断；不拆登记仓库根 `config/file-size-exemptions.json`。

## 已实现

| 路由 | 页面 | 接口 |
|---|---|---|
| `/` | 首页（按 `home_modules` 顺序） | site、startup、banner、links、category、featured/hot/guess |
| `/search` | 搜索 + 热门词 | `v1.vod?wd=` |
| `/filter`、`/type/:id` | 片库筛选：分类/地区/年份/语言/题材/排序 | `v1.vod`、`v1.vod/types` |
| `/rank` | 追更榜 / 总榜 | `v1.vod/vodPhbAll` |
| `/login` | 登录（同源 Cookie） | `v1.auth/login` |
| `/register`、`/findpass` | 注册 / 短信找回密码 | `v1.auth/register`、`registerSms`、`findpasssms`、`findpass` |
| `/me` | 个人中心（资料、积分、会员态、观看时长） | `v1.user/detail` |
| `/me/favs` | 收藏（分页、取消收藏） | `v1.user/favs`、`v1.user/ulog` |
| `/me/history` | 最近观看 | `v1.user/videoProgressList` |
| `/me/points` | 签到、每日任务、分享奖励 | `v1.user/sign`、`task`、`shareInfo`、`shareScore` |
| `/me/vip` | 会员套餐、支付渠道、下单/查单、积分兑换 | `v1.user/groups`、`payChannels`、`order`、`redeemPlan`、`payTip` |
| `/me/orders` | 订单列表与状态 | `v1.user/orderList` |
| `/me/card` | 卡密兑换（单码/历史两段） | `v1.user/buy` |
| `/me/withdraw` | 提现申请、收款码上传 | `goldTip`、`goldWithdrawApply`、`upload/withdraw` |
| `/me/messages` | 消息列表、批量已读 | `v1.main/messages`、`messageRead` |
| `/me/feedback` | 留言反馈与最近留言 | `v1.gbook` |
| `/topic`、`/topic/:id` | 专题列表 / 详情片单 | `v1.topic/topicList`、`topicDetail` |
| `/live` | 直播频道与分组 | `v1.zhibo` |
| `/shortplay`、`/shortplay/:id` | 短剧海报墙 / 选集 | `v1.vod`、`v1.vod/detail` |
| `/watch/:vod/:sid/:nid` | 站内播放：试看、积分解锁、断点续播、弹幕、评论 | `v1.vod/playUrl`、`v1.shortPlay/unlock`、`v1.user/checkVodTrySee`、`v1.vod/videoProgress`、`v1.danmu`、`v1.comment` |
| `/terms` | 服务条款 | 静态 |
| `/about` | 关于 | 静态 |

`/vod/:id`、`/play/:vod/:sid/:nid` 由 Go 服务端渲染（详情页与匿名分享页），SPA 不注册。
分享页给解析线路兜底，并提供跳 `/watch/...` 的入口；站内播放、弹幕、评论都在 SPA 内完成。
