<p align="center">
  <img src="docs/images/hero.webp" alt="Starveil">
</p>

<h1><b>星幕 Starveil</b></h1>

Android 客户端 + iOS 客户端 + 独立 Go 后端 + Web/运营后台。**不依赖苹果 CMS**，内容、用户、订单、采集与后台全部自持。

> **迁移公告（2026-11-21）**
>
> 本项目已改为独立后端：服务端在 `starveil-server/`（Go + MySQL + Redis），前端在
> `starveil-server/frontend/`（同一 package 构建 C 端网页与运营后台）。
>
> 早期版本中的 **PHP 苹果 CMS 插件已从仓库彻底删除，不再维护**：不提供安装、升级、
> 兼容或问题支持。此前 fork 过旧版的用户请按下面「快速开始 → 服务端」重新部署，
> 不要再使用旧插件；旧库数据用 `starveil-server/tools/import` 迁移。

**本项目只提供技术实现，不提供任何视频内容、内容源或可运营的服务端实例。** 使用前请先读 [DISCLAIMER.md](DISCLAIMER.md)。

---

## 它是什么

四个可以独立部署、通过固定契约通信的部分：

| 部分 | 技术栈 | 位置 | 规模 |
|---|---|---|---|
| Android 客户端 | Kotlin / Compose / Media3 / Retrofit | `app/` `core/` `feature/` | 18 个 Gradle 模块（10 个业务 feature + 6 个 core + `:app` + `:tools:detekt-rules`），含 AI 找片助手与求片、评论互动 |
| iOS 客户端 | Swift 6 / SwiftUI / AVFoundation / URLSession | `starveil-ios/` | 15 个 SwiftPM target（8 个业务 Feature + 6 个 Core + `StarveilAppKit`）+ Xcode App 壳 + `StarveilGate` 闸门，支持 iOS 16+ / iOS 26 液态玻璃、红果 CENC 回环解密、AI 找片与多模式在线更新 |
| Go 后端 | Go 1.26 / MySQL 5.7+ / Redis | `starveil-server/` | 客户端 101 个 action 注册、后台 110 个 action（141 个方法）、102 个前向迁移（`0001`..`0103`） |
| Web 与后台 | React / Vite / Tailwind | `starveil-server/frontend/` | C 端页面（黑白极简 + Material 3 圆角 + AI 找片/求片/评论互动/今日任务）+ `/admin/` 运营后台（含 Android/iOS/Web 三端首页预览、双端版本下发与运营助手），一次构建两个入口 |

客户端按 `{code,msg,data}` 响应壳调用 `/api/v1.*`，后台走 `/admin/api/`；两条链路都在同一个 Go 进程里。

## 界面

桌面端：C 端 Web 首页，以及运营后台的首页装修、概览与登录页。

<p align="center">
  <img src="docs/images/screens-desktop.webp" alt="C 端 Web 与运营后台" width="100%">
</p>

移动端（Android）：首页、AI 找片、播放、我的。

<p align="center">
  <img src="docs/images/screens-android.webp" alt="Android 客户端" width="100%">
</p>

## 它不包含什么

这一点比功能列表重要，因为它决定你拿过去能做什么、不能做什么：

- **不含任何影片数据、分类数据、播放地址。** 内容要你自己导入或录入。
- **不含任何采集源或源站凭据。** 后端自带采集模块（源站配置、队列、解析与入库），但不附带任何源站地址、账号或影片数据；采什么、是否有权采，由部署者自己负责。
- **不含任何服务端地址。** 客户端要连哪个站，由构建时的配置决定，仓库里没有内置默认域名。
- **不含任何密钥。** 支付商户号、短信网关、广告 SDK key、SSV 密钥全部走后台配置或环境变量。
- **不含广告位。** 广告平台账号、广告位 ID 需要你自己申请并在后台填写。
- **不含用户数据。** 没有任何种子账号、测试凭据或导出数据。

## 采集模块

后端**包含采集能力**，不是"只读现成片库"：

- 源码在 `starveil-server/internal/collect/`：源站配置、Redis 队列、worker、XML/JSON 解析、分类/播放器绑定、剧集拆分、幂等入库。
- 后台「采集」页负责选源、绑定分类、入队、查看任务历史；定时任务调度器也可触发采集。
- 出站请求有 SSRF 白名单：拒绝私网、回环、CGNAT 与云主机元数据地址。
- 仓库不附带任何源站地址、账号或影片数据；采集目标的授权、内容合法性与使用后果由部署者负责。

## 项目特殊性

如果你打算接手或二次开发，这几条不读会踩坑：

1. **客户端与服务端同仓但不同进程，契约是唯一纽带。** 改字段名、改响应结构必须两端同时改，否则运行时静默降级（`@JsonNames` 只覆盖少数字段）。接口清单见 [`docs/api-endpoints.md`](docs/api-endpoints.md) 与 [`docs/api-usage.md`](docs/api-usage.md)。

2. **`apikey` / `keytime` 服务端强制校验（HMAC-SHA256 + ±5 分钟防重放）。** 服务端 `SignatureGate` 对客户端 `/api/v1.*` 无条件校验 `HMAC-SHA256(API_SIGNATURE_SECRET, "<keytime>\n<UPPER_METHOD>\n<PATH>")`（未签名、旧版 MD5、超时或跨接口重放一律 403 fail-closed）；同源 Web 浏览器请求由服务端严格校验 `Origin` / `Referer` / `Sec-Fetch-Site` 放行（不在前端打包密钥）；支付回调、广告 SSV 与公开 iOS 清单走显式白名单。Android 构建期通过 `STARVEIL_API_SIGNATURE_SECRET`（或 `local.properties` 的 `starveil.apiSignatureSecret`）注入；iOS 需在 macOS 同步改造 `ApiSignature` 为同算法并过 `./starveil-ios/scripts/gate.sh`。注意接口签名是防直接裸调/防重放层，用户身份鉴权与越权控制仍由服务端会话 Cookie 与路由白名单兜底。

3. **定时任务用 MySQL `GET_LOCK` 选主，上传存储已抽象统一接口。** 多个 API 实例同时存在时只有 leader 执行订单治理、对账与 `cron_task`；上传（后台素材、头像、提现收款码）通过 `internal/platform/storage.Store` 解耦，默认 `STORAGE_DRIVER=local`（落本机 `UPLOAD_DIR`，默认 `data/uploads`，零破坏兼容单机部署），多机扩容切换 `STORAGE_DRIVER=s3` 并配置 `S3_*` 即可对接 S3/OSS/COS/R2/MinIO。

4. **迁移只增不改。** `starveil-server/migrations/` 文件名即版本号，运行时会校验已应用脚本的 checksum；改历史迁移会让 `/readyz` 直接 503。

5. **采集队列依赖 Redis，但 `/readyz` 只检查 MySQL。** Redis 挂了只影响采集页，不该摘掉整站流量。

6. **客户端启动配置缓存与刷新边界**：Android 端 `DefaultStartupRepository` 具备 5 分钟进程内 TTL，前后台切回时会静默回源刷新并广播最新配置（刷新失败保留已有好数据）；iOS 端 `LiveStartupRepository` 走本地磁盘 SWR 快照，当前仅在冷启动时拉取，前后台切回暂不自动重拉。

7. **C 端与后台是同一个前端 package。** 两个入口共享依赖与构建链：C 端在 `frontend/src/`，后台在 `frontend/admin/src/`，`npm run build` 一次产出 `dist/` 与 `dist/admin/`。不要再引入第二套前端工程。

## 快速开始

### Android 客户端

需要 JDK 21（与 CI `.github/workflows/android.yml` 一致）、Android Studio 最新稳定版。

**本项目不发布预编译 APK / IPA。** 站点地址在编译期注入，每个人的后端不一样，所以必须自己打包——release workflow 也是因此不做。打包方法见下。

```bash
git clone <repo>
cd Starveil
./gradlew :app:assembleDebug
```

构建前必须配置你的站点地址（见下面的已知阻塞项）。提交前跑闸门：

```bash
./gradlew check
```

它聚合编译、单元测试、Android Lint、detekt 和四道规范闸门（文件行数、颜色令牌、依赖方向、安全基线）。Windows 上内存吃紧可加 `--max-workers=1`。

### iOS 客户端

需要 macOS 与 Xcode 26（Deployment Target 为 iOS 16.0+，iOS 26 真机/模拟器自动启用原生液态玻璃视觉）。

构建前在 `starveil-ios/App/Config/Local.xcconfig`（不入库）或构建环境注入 `STARVEIL_API_HOST`（`https://你的域名`），随后用 Xcode 打开 `starveil-ios/Starveil.xcodeproj` 运行或归档。提交前跑闸门：

```bash
./starveil-ios/scripts/gate.sh
```

它聚合 SwiftLint 严格检查、`StarveilGate`（文件行数、模块依赖图、安全基线、`View.body` 长度与豁免审计）、SwiftPM 严格并发编译与单元测试（零警告），以及 `xcodebuild` iOS 模拟器构建校验。

### 服务端

需要 Go 1.26+、MySQL 5.7+（utf8mb4；8.0 也支持）、Redis。完整部署（Nginx、systemd、备份）见 [`starveil-server/docs/deploy.md`](starveil-server/docs/deploy.md)。

```bash
cd starveil-server

# 建库 + 跑迁移（DB_DSN 换成自己的库）
DB_DSN="user:pass@tcp(127.0.0.1:3306)/starveil?parseTime=true&charset=utf8mb4" go run ./cmd/migrate

# 启动 API（首次启动会从 ADMIN_PASSWORD 创建后台账号）
DB_DSN="..." ADMIN_PASSWORD='<至少 8 位>' ENV=dev ADDR=:8080 go run ./cmd/api

# 提交前跑闸门
go run ./tools/gate
```

一键部署脚本是 `starveil-server/scripts/deploy.sh`，配置模板是 `starveil-server/.env.example`。
生产部署使用 `releases/<release>` + `current` 软链原子切换，健康检查失败自动回滚；
nginx 安全头、后台 IP 白名单、备份与健康检查 timer 见 [`starveil-server/docs/deploy.md`](starveil-server/docs/deploy.md)。

### Web 与运营后台

```bash
cd starveil-server/frontend
npm ci
npm run dev        # C 端 http://localhost:5173
npm run dev:admin  # 后台 http://localhost:5174/admin/
npm run build      # dist/ + dist/admin/
npm run gate       # typecheck + lint + 令牌/行数/边界/语料 + 单测
```

开发态的 `/api`、`/admin/api` 由 Vite 代理到 `127.0.0.1:8080`。

## 已知阻塞项

这些是真实的未完成项，不要以为克隆下来就能上线：

- **站点地址与接口签名密钥在编译期注入**：Android 靠 `STARVEIL_API_HOST` / `starveil.apiHost` 与 `STARVEIL_API_SIGNATURE_SECRET` / `starveil.apiSignatureSecret`（Release 构建缺失密钥直接失败；`check` 与 debug 允许占位）；iOS 靠 `starveil-ios/App/Config/Local.xcconfig` 或构建环境变量 `STARVEIL_API_HOST`（未配时启动 fail-fast）——**第一次构建前先填自己的 `https://` 域名与服务端一致的 `API_SIGNATURE_SECRET`**。
- **iOS 端已知边界**：不走 App Store 上架链路（支持软件源未签名 IPA / UDID 证书站分发页 / 企业或 Ad-Hoc OTA 三种在线更新模式）；固定极简影院深色主题与 iOS 26 原生悬浮底栏（固定首页 / 短剧 / 搜索，不消费后台 `bottom_tabs` 与 `app_theme_ui` 配置）；首页暂未实现直播模块；iOS 端 `ApiSignature` 需在 macOS 同步切至 HMAC-SHA256 才能通过服务端强制签名门。
- **支付只实测了易支付（Epay）**，微信/支付宝原生参数未接。
- **默认按单机本地存储部署**：调度器已有 MySQL leader 锁，上传默认 `STORAGE_DRIVER=local`（`data/uploads`）；多主机扩容只需配置 `STORAGE_DRIVER=s3` 及 `S3_*` 即可切至对象存储（无需改 Nginx）。
- **短剧广告 SSV 接口已就绪，但客户端 `AdGateway` 仍是 Noop**，需要你接入真实广告平台后才能真正解锁。

## 社区

- **Telegram 群组**：https://t.me/+vLgkzhHZ9c44YzA1
- **问题反馈**：[GitHub Issues](https://github.com/RemotePinee/Starveil/issues)

除上面这个链接外，本项目没有其它 Telegram 群、微信群或 QQ 群。
任何以本项目名义建立的其它群组都与作者无关。

## 文档

| 文件 | 内容 |
|---|---|
| [DISCLAIMER.md](DISCLAIMER.md) | 使用限制与免责声明，**部署前必读** |
| [AGENTS.md](AGENTS.md) | 工程硬约束（模块依赖、文件规模、颜色令牌、禁止清单） |
| [starveil-server/README.md](starveil-server/README.md) | 后端目录、闸门、当前状态与本地运行 |
| [starveil-server/docs/deploy.md](starveil-server/docs/deploy.md) | 部署、CI、备份与恢复 |
| [starveil-server/docs/go-live.md](starveil-server/docs/go-live.md) | 上线检查单 |
| [docs/api-endpoints.md](docs/api-endpoints.md) | 客户端接口契约（路径、参数、响应、数据来源） |
| [docs/api-usage.md](docs/api-usage.md) | 客户端实际调用的接口清单与改接口规则 |
| [docs/security.md](docs/security.md) | 安全基线、权限白名单与服务端职责 |
| [docs/testing.md](docs/testing.md) | 测试策略 |
| [docs/design-system.md](docs/design-system.md) | 设计令牌 |
| [docs/code-standards.md](docs/code-standards.md) | 代码规范 |
| [docs/web-architecture.md](docs/web-architecture.md) | Web 与后台的模块边界 |
| [docs/hongguo.md](docs/hongguo.md) | 红果短剧加密链路的技术说明（只讲结构与原理，不含实现） |

## 授权

本项目以 **[PolyForm Noncommercial License 1.0.0](LICENSE)** 发布。

- **允许**：任何非商业目的的使用、修改与分发，包括个人学习、研究、实验、业余项目，以及慈善机构、教育机构、公共研究机构、公共安全与卫生机构、环保组织、政府机构的使用（不论其经费来源）。
- **需要单独授权**：任何商业用途。包括但不限于以本项目或其修改版对外提供付费、带广告或代运营的服务，销售，随商业产品分发，企业内部经营性使用。
- **必须保留**：分发时须一并提供本许可证全文或其 URL，以及 `Required Notice` 版权行。见 LICENSE 的 Notices 一节。

**这不是 OSI 认证的开源许可证，属于 source-available（源码公开）。** GitHub 等平台的 "Open Source" 标签不适用，请按 "Source Available" 描述本项目。

商业授权、定制与技术支持：通过仓库 issue 联系，标题注明 `[commercial]`。

**许可证只约束代码本身的著作权，不构成对任何内容、数据或运营行为的授权**，用途与责任边界见 [DISCLAIMER.md](DISCLAIMER.md)。

---

## 免责声明摘要

完整条款见 [DISCLAIMER.md](DISCLAIMER.md)。摘要不替代全文。

- 本项目是技术工具，**不附带任何内容授权**。用它搭站播放什么，由你决定，也由你负责。
- **采集他人影视内容并公开传播，属于实施信息网络传播行为**，未获权利人许可即侵权，与是否使用本项目无关。本项目不提供采集源，也不为这类用途提供支持。
- 在中国大陆以影视点播对外提供服务，需要 ICP 备案、《信息网络传播视听节目许可证》等资质。**这些资质对个人与普通民营主体基本不可得**，请先确认自己具备再谈技术部署。
- 免责声明**不能**免除使用者自身的侵权责任。它划清的是作者与使用者之间的责任边界，不是使用者的护身符。
- 作者不对任何人使用本项目的后果承担责任，也不对任何特定用途作出适用性担保。

如你代表权利人认为本仓库内容侵犯权益，见 DISCLAIMER.md 末尾的联系方式。

## 友情链接

- [LINUX DO - 新的理想型社区](https://linux.do/)
