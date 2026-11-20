# Starveil 后端独立化：依赖审计 + 采集协议 + 技术栈 + 开发计划

> 目标：**完全不依赖 macCMS 的独立后端**。内容、分类、用户、积分、采集、运营后台全部自持。
> 采集侧要求：**与 macCMS 采集接口 100% 兼容** —— 任何能被 macCMS 采的资源站，改个 URL 就能被新后端采。
> **状态（2026-11-21）：迁移已完成。** 独立后端位于 `starveil-server/`；旧 PHP 插件
> （`server/starveilapi`，ThinkPHP 5.0.24）已从仓库删除，不再维护。本文保留为设计与迁移记录。
> 依赖清单与采集协议来自旧插件源码逐行核对（`application/common/model/Collect.php`、`mac_collect` 建表语句）。

---

## 1. 依赖审计：哪些独立、哪些绑着 macCMS

### 1.1 绑 macCMS（读）

| macCMS 表 | 谁在读 | 读什么 |
|---|---|---|
| `mac_vod` | `Repo/Vods.php`、`Repo/Blocks.php`、`Repo/Links.php` | 列表/详情/筛选/榜单/试看判定/播放源、专区与快捷入口选片 |
| `mac_type` | `Repo/Vods.php`、`Service/Startup.php` | 分类树、筛选参数、启动配置下发的分类 |
| `mac_user` | `Repo/Users.php`、`Auth/Session.php`、`Service/Account.php`、`Service/Payment.php`，另有三处直读：`CommentController:161`、`GbookController:33`、`UserController:447` | 账号、密码、昵称、头像、积分、会员组、`user_random` |
| `mac_group` | `Repo/Users.php`、`Service/Plans.php` | 会员等级与价格 |
| `mac_plog` | `Repo/Plog.php` | 积分/观看流水 |

### 1.2 绑 macCMS（写，仅四处）

| 位置 | 动作 |
|---|---|
| `Repo/Users.php:64` | 注册写 `mac_user` |
| `Repo/Users.php:196` | 改密 / 登录时把旧 md5 升级 bcrypt |
| `Auth/Session.php:150,184` | 登录发 cookie 前写 `user_random` |
| `Repo/Plog.php:49` | 积分/观看流水写 `mac_plog` |

### 1.3 依赖 macCMS 全局函数

`mac_hash_password_for_column`、`mac_verify_password`、`mac_get_ip_long`、`mac_url_img`、`mac_param_url`、`mac_filter_words`。

### 1.4 完全独立（只动 `cuican_*` + 第三方）

启动配置装配、轮播/精选/快捷入口/推送/消息/版本、广告位与 SSV、支付下单回调、短剧解锁、上传、专题、直播、弹幕、留言、评论（仅昵称头像读 `mac_user`）、订单/卡密/提现/任务/签到/收藏，以及 28 个后台页面。

**结论**：要自己长出来的只有四块 —— 内容库、用户与积分、采集、分类。其余约 80% 业务逻辑可直接搬。

---

## 2. 采集协议（与 macCMS 采集接口逐字段兼容）

macCMS 不绑定具体资源站，它按协议采集。新后端实现同一套协议即可，**不改资源站、不改 URL**。

### 2.1 源配置（对应 `mac_collect`）

| 字段 | 含义 | 我们的列 |
|---|---|---|
| `collect_name` | 源名称 | `collect_site.name` |
| `collect_url` | 接口地址 | `collect_site.url` |
| `collect_type` | `1` XML / `2` JSON / `0` 自动（先 JSON，失败再 XML） | `collect_site.format` |
| `collect_mid` | 模块（1=视频） | `collect_site.module` |
| `collect_param` | 附加参数（base64，原样拼到 URL 末尾） | `collect_site.extra` |
| `collect_filter` / `_from` / `_year` | 按播放器/年份过滤 | `collect_site.filter_*` |
| `collect_sync_pic_opt` | `0` 跟随全局 / `1` 开 / `2` 关 | `collect_site.sync_pic` |

`cjflag = md5(collect_url)`：分类绑定的键前缀，必须一致，否则绑定全失效。

### 2.2 请求

```
GET {collect_url}?ac={list|videolist}&t={分类id}&pg={页码}&h={最近N小时}&ids={指定id}&wd={关键词}
    + base64_decode(collect_param) 原样拼接
```

- `ac=list` → 只返回分类表；**任何非 `list` 的 ac 一律改写成 `videolist`**（macCMS 源码就是这么做的）。
- `h` 非空时按小时增量；`ids` 用于指定片补采；`wd` 用于搜索。
- 分页字段缺失时按 macCMS 的 `calcPageCount` 规则推算：优先远端 `pagecount`，否则 `recordcount / pagesize` 向上取整，`pagesize` 缺失按 1 处理。

### 2.3 XML 响应

```xml
<rss>
  <list page="1" pagesize="20" recordcount="100" pagecount="5">
    <video>
      <id>1001</id><tid>5</tid>
      <name>谷雨</name><subname/><note>更新至 12 集</note><type>国产剧</type>
      <pic>https://cdn/x.jpg</pic>
      <lang>国语</lang><area>大陆</area><year>2026</year>
      <state>12</state><actor/><director/><des>简介</des><last>2026-11-13 10:00:00</last>
      <dl>
        <dd flag="qq">第1集$https://a/1.m3u8#第2集$https://a/2.m3u8</dd>
        <dd flag="youku">第1集$https://b/1.m3u8</dd>
      </dl>
    </video>
  </list>
  <class><ty id="5">国产剧</ty></class>
</rss>
```

字段映射（**照 macCMS 逐条对**）：

| XML | 内部列 |
|---|---|
| `id` | `vod.source_vod_id` |
| `tid` | 经 `cjflag_tid` 绑定后 → `vod.category_id`，未绑定记 0 |
| `name` / `subname` / `note` / `type` | `name` / `sub_name` / `remarks` / 源分类名 |
| `pic` / `lang` / `area` / `year` | `poster` / `lang` / `area` / `year` |
| `state` | `vod.serial`（非空则视为未完结） |
| `actor` / `director` / `des` | `actor` / `director` / `blurb` |
| `last` | `source_updated_at` |
| `dl > dd[flag]` | 播放源名 + `#` 分集串 |

### 2.4 JSON 响应

```json
{
  "page": 1, "limit": 20, "total": 100, "pagecount": 5,
  "class": [{ "type_id": 5, "type_name": "国产剧" }],
  "list": [{
    "vod_id": 1001, "type_id": 5, "vod_name": "谷雨", "vod_pic": "https://cdn/x.jpg",
    "vod_lang": "国语", "vod_area": "大陆", "vod_year": "2026",
    "vod_remarks": "更新至 12 集", "vod_serial": "12", "vod_actor": "", "vod_director": "",
    "vod_content": "简介", "vod_time": "2026-11-13 10:00:00",
    "dl": { "qq": "第1集$https://a/1.m3u8#第2集$https://a/2.m3u8" }
  }]
}
```

注意两处与 XML 不同：
- **JSON 分支 macCMS 不做字段重命名**（`$array_data[$key] = $v` 整条透传），所以键名就是 `vod_*`；
- 播放源来自 `dl` 对象，键名即 `flag`。

### 2.5 剧集串解析（两端一致）

```
vod_play_from = implode('$$$', [flag...])
vod_play_url  = implode('$$$', ['第1集$url#第2集$url'...])
```

- `$$$` 分源，`#` 分集，`$` 分「集名$地址」；分集顺序按 `sortPlayUrls` 规则整理。
- `collect_param` 含 `ct=1` 时写入 `down_*`（离线下载）而不是 `play_*`。
- 新后端把它拆进 `vod_episode(vod_id, source_index, episode_no, title, url)`，**输出 DTO 时再拼回同样结构**，客户端无感。

### 2.6 绑定、过滤、图片

- **分类绑定**：`cjflag_typeid` → `category.id`；未绑定落 `category_id = 0` 并在后台标红（macCMS 同样丢弃未绑定分类的片）。
- **播放器绑定**：源 `flag` → 本地 `source`，未登记则按原样保留。
- **过滤**：`collect_filter_from`（排除某些播放器）、`collect_filter_year`（排除某些年份）。
- **图片同步**：开启时下载 `poster` 到对象存储，落 `vod.poster` 为自有 URL；关闭则保留源地址。
- **SSRF 防护**：macCMS 在 `checkCjUrl` / `validateRemoteUrl` 拦内网与回环；新后端同样拦截私网/回环/云元数据地址，并限制重定向次数（用户填的 URL 会被服务端请求）。

### 2.7 幂等与增量

- 唯一键 `(collect_site_id, source_vod_id)`：重复采集只更新，不新增。
- 剧集按 `(vod_id, source_index, episode_no)` upsert；集数变少时旧集标记 `status='broken'` 不物理删。
- 增量用小时间窗（`h=1~6`）+ 全量兜底（每日一次），失败按指数退避重试，采集健康度进 `/metrics`。
- 错误码沿用 macCMS 语义：`1001` 取不到内容、`1002` 解析失败、`9001` cjflag 校验失败。

### 2.8 验收

`test/fixtures/collect/` 放夹具：`xml-list.xml`、`xml-videolist.xml`、`json-list.json`、`json-videolist.json`、脏 CDATA 版、HTML 错误页版、限频 429 版。
每条夹具都要有 golden 转换结果（源字段 → 我们的列），进 CI；任何字段映射被改动，golden 先红。

---

## 3. 技术栈（定稿）

| 层 | 选型 | 理由 |
|---|---|---|
| 语言 | **Go 1.24** | 单二进制、并发采集、静态类型可做闸门 |
| HTTP | **chi v5** + 自写 `v1.<domain>/<action>` 分发 | 保住客户端现有 URL 与 `{code,msg,data}` 壳 |
| 契约 | **OpenAPI 3.1** + `oapi-codegen` + `openapi-typescript` | 契约唯一真相，生成零 drift |
| 数据 | **sqlc** + MySQL 8 + `goose` | SQL 可审、无 ORM 魔法 |
| 缓存/队列 | **Redis 7** | 榜单、限流、采集任务队列 |
| 存储 | **S3 兼容**（MinIO / OSS） | 封面与剧照自持 |
| 采集 | 独立 `cmd/worker`（cron + 表驱动任务） | 实现第 2 节协议 |
| 观测 | `slog` + OpenTelemetry + Prometheus | 单一日志出口 |
| 测试 | `testing` + `testcontainers-go` + `httptest` 契约快照 | 用客户端 DTO 夹具当基线 |
| 后台 | **React 19 + Vite + Tailwind v4 + shadcn/ui + TanStack Table/Query** | 表格表单生产力、源码可控、视觉不受模板绑架 |
| 部署 | Docker Compose → K8s 可选；nginx 把 `/api/*` rewrite 到 Go | 客户端零改动 |

**不选**：ThinkPHP 5（EOL，PHP 8 弃用告警会被 `think\Error` throw 成 500）、Laravel、Next.js（后台是内网 SPA）。

---

## 4. 自持数据模型

```sql
category(id, parent_id, name, sort, source_type_id, created_at, updated_at)
vod(id, name, sub_name, category_id, class, area, year, lang, remarks, serial,
    poster, blurb, actor, director, score, hits,
    status ENUM('draft','published','offline'),
    source_site_id, source_vod_id, source_updated_at,
    created_at, updated_at, deleted_at,
    UNIQUE KEY uk_source (source_site_id, source_vod_id))
vod_episode(id, vod_id, source_index, episode_no, title, url, encrypted,
            status ENUM('ready','pending','broken'), created_at,
            UNIQUE KEY uk_ep (vod_id, source_index, episode_no))
collect_site(id, name, url, format, module, extra, filter_from, filter_year, sync_pic)
collect_bind(site_id, source_type_id, category_id)   -- cjflag_tid 的等价物
account(id, username, nickname, avatar, password_hash, password_algo,
        group_id, points, user_random, created_at, updated_at, deleted_at)
member_group(id, name, price_cents, days, sort)
points_ledger(id, account_id, kind, points, balance_after, remarks, created_at)
play_log(id, account_id, vod_id, episode_no, position_ms, created_at)
favorite(account_id, vod_id, created_at)
```

替代关系：`mac_vod`→`vod`+`vod_episode`、`mac_type`→`category`、`mac_user`→`account`、`mac_group`→`member_group`、`mac_plog`→`points_ledger`、`mac_collect`→`collect_site`+`collect_bind`。
`cuican_*` 21 张表原样迁入。

---

## 5. 必须保住的兼容点

| 兼容点 | 做法 |
|---|---|
| `/api/v1.<domain>/<action>` | nginx rewrite 到 Go，路径一字不改 |
| 响应壳 `{code,msg,data}` | 统一中间件，错误码集中 |
| 登录 cookie `md5(user_random-user_name-user_id-)` | 自持 `user_random`，算法照抄 |
| 密码哈希 | 保留原 md5/bcrypt + `password_algo`，登录即升级 bcrypt |
| 播放地址结构 | 由 `vod_episode` 组装，DTO 与现在逐字段一致 |
| 支付回调 `/v1.Payment/notify` | 路径永久保留，订单号规则不变 |
| `home_modules` / `bottom_tab_icons` | 设置项名字与语义不变 |
| 采集站 URL | 原样可填，协议见第 2 节 |

---

## 6. 闸门（与客户端 `./gradlew check` 同构）

`make gate` 聚合 11 道，本地与 CI 同一目标：

| # | 闸门 | 工具 | 阈值 |
|---|---|---|---|
| 1 | 格式 | `gofmt -l`、`goimports` | 零容忍 |
| 2 | 静态检查 | `golangci-lint`（errcheck/gosec/revive/staticcheck/bodyclose/sqlclosecheck/dupl） | 0 issue |
| 3 | 规模 | `funlen 40` / `argument-limit 5` / `nestif 3` | 同客户端 |
| 4 | 复杂度 | `cyclop 10`、`gocognit 15` | 同客户端 |
| 5 | 单测 + 竞态 | `go test -race ./...` | 全绿 |
| 6 | 覆盖率 | `-coverprofile` | domain ≥80%、order/pay ≥90%、总 ≥65% |
| 7 | 契约 | 重新生成 + `git diff --exit-code`；`oasdiff breaking` | 零 drift |
| 8 | 迁移 | `goose up→down→up`；`atlas migrate lint` | 无破坏性 DDL |
| 9 | 安全 | `gosec`、`govulncheck`、`gitleaks`、禁片段表 | 0 高危 |
| 10 | 规模线 | `tools/gate/filesize`（400/450）、`deps`、`tokens` | 0 违规 |
| 11 | 采集夹具 | 第 2.8 节 golden 比对 | 全绿 |

禁片段：硬编码 `password|secret|token` 字面量、明文 `http://`（除 localhost）、`InsecureSkipVerify`、`fmt.Print*`、请求路径 `panic(`、handler 拼 SQL、日志打完整播放地址。

---

## 7. 开发计划

| 阶段 | 内容 | 工期（单人） | 验收 |
|---|---|---|---|
| **M0 骨架 + 契约** | `openapi.yaml`（54 路由）、Go 骨架、11 道闸门、CI 全绿 | 1 周 | `make gate` 绿；生成零 drift |
| **M1 内容域** | `category/vod/vod_episode`、列表/详情/筛选/榜单/试看/剧集组装；ETL 从 `mac_vod` 导入 | 1.5 周 | 首页/详情/筛选/播放地址与现网逐字段一致 |
| **M2 用户域** | `account/member_group/points_ledger/favorite/play_log`、登录注册短信、积分、会员组、订单支付、提现；导入 `mac_user` 保留哈希 | 2 周 | 老账号可登录、哈希升级、cookie 校验一致 |
| **M3 采集域** | **第 2 节协议全量实现**：XML/JSON 解析、list/videolist、分类与播放器绑定、剧集解析、图片转存、增量调度、幂等、失败重试、采集健康度、资源站中心页面 | 2.5 周 | 用 macCMS 现网资源站直接跑通全量+增量；夹具 golden 全绿；幂等重跑零重复 |
| **M4 运营后台** | 首页编排（`home_modules`、`bottom_tab_icons`、dock）、精选/专区/专题/直播/推送/版本/广告/支付渠道/提现审核/用户 | 2.5 周 | 后台完成一次完整首页编排并发布到 staging |
| **M5 切流下线** | nginx 灰度、双跑对账、回滚演练、关闭 macCMS | 1 周 | p95 与错误率不劣化；回滚 < 5 分钟 |

合计约 **10.5 周（单人）/ 6 周（双人）**。迁移期间 PHP 插件曾保持在线，按 `v1.<domain>` 逐段接管；M5 完成后已下线并删除。

### 一次性数据迁移

1. `mac_vod` → `vod` + `vod_episode`（拆 `$$$`/`#`/`$`）。
2. `mac_type` → `category`（保留 `type_pid` 层级与排序）。
3. `mac_user` → `account`（`user_pwd` 原样 + 标算法，`user_random` 原样搬）。
4. `mac_plog` → `points_ledger`（按 `plog_type` 映射收支，回填 `balance_after`）。
5. `mac_collect` → `collect_site` + `collect_bind`（**现有采集站配置可直接搬，不用重录**）。
6. `cuican_*` 21 张表直接导入。

脚本进 `tools/etl/`，幂等、带 `--dry-run` 与差异报告。

---

## 8. 风险

| 风险 | 处理 |
|---|---|
| 老用户密码哈希迁移 | 保留原串 + 登录升级；抽检 200 个账号做虚拟登录 |
| cookie 失效导致全量掉线 | `user_random` 原样搬迁；灰度期两套校验并存 |
| 播放地址解析与现网不一致 | 现网 `vod_play_url` 抽 500 条 golden 比对，进 CI |
| 脏 XML / 非标准 JSON | 夹具覆盖脏 CDATA、错误页、429；解析失败只跳过单条 |
| 采集源反爬 / 断流 | 分级重试 + 健康度指标 + 后台失败明细 |
| 分页/榜单 SQL 语义差异 | 每条查询配 golden 用例 |
| 单机磁盘（本机刚出坏块） | 生产独立数据盘 + 每日备份到对象存储 |

---

## 9. 待确认

1. 联调用哪几个现网资源站（仅用于验收样本，代码不写死站点）。
2. 是否保留旧 cookie 兼容（推荐保留，客户端零改动）。
3. 后台前端就用 React 19 + shadcn（我按这个开工）。
