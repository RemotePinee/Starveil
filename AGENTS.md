# Starveil — 工程硬约束（AI 与人类共同遵守）

> 本文件是**规则**，不是介绍。凡与本文件冲突的临时想法、示例代码、第三方教程，一律以本文件为准。
> 可执行部分已落到 Gradle 任务（`verifyFileLength`、`verifyModuleGraph`、`verifySecurityBaseline`）
> 与 detekt 自定义规则集（ruleset id `starveil`，实现见 `tools/detekt-rules`），
> 违反会在 `./gradlew check` 阶段直接失败。
> 文档没写但检查器能查的，以检查器为准。

## Postmortem（修 bug 前先看，修完要写）

- **修 bug 前**先搜 `postmortem/`（`grep -ril "<关键词>" postmortem/`），读相关复盘；根因、教训、相关文件都在里面。
- **修完**在 `postmortem/` 新增或更新一篇报告（格式见 `postmortem/TEMPLATE.md`），编号取当前最大 + 1，并更新 `postmortem/README.md` 索引。
- 提交信息末尾写 `(postmortem NNN)`；来自 issue 的修复写 `Reported by <name> on GitHub (#N).`。
- 发版/部署前可手动触发 `.github/workflows/postmortem-check.yml`（`postmortem / check`），让 AI 对照历史复盘检查本次改动的回归风险；打 `v*` tag 会自动触发 `postmortem-generate.yml` 生成复盘报告、提 PR 并合并回 main。

## 0. 提交前唯一闸门

```bash
./gradlew check                 # Android 客户端
./starveil-ios/scripts/gate.sh  # iOS 客户端（SwiftLint + StarveilGate + swift test + xcodebuild）
node --test scripts/gates/commit-size.test.mjs scripts/gates/commit-size-e2e.test.mjs  # 提交规模门禁红绿对抗自检
```

改哪个端，对应闸门必须全绿。提交规模统一受 `scripts/gates/commit-size.mjs` 约束（上限 30 有效文件 / 1500 有效行，精确排除锁文件，阻断式运行于 `scripts/hooks/pre-commit` 与 `.github/workflows/pr-size.yml`，并自带红绿对抗测试与门禁自身防降级自检）。Android `./gradlew check` 聚合：编译、单元测试、Android Lint、detekt，以及三个 Gradle 规范闸门
（文件行数、依赖方向、安全基线），共五道；iOS `./starveil-ios/scripts/gate.sh` 执行同构约束（Swift 6 零警告严格并发、400/450 行数、SwiftPM 模块依赖图、安全基线、`View.body <= 80` 机器拦截与豁免审计）。任何一项红，视为未完成。

> **推送前必做（只推 GitHub）**：每次推送前必须先执行 `git pull --rebase origin main`——GitHub Actions 会自动往 `main` 写入提交（升版、postmortem PR 合并、`issue-agent` 自动修复），本地不先 rebase 拉取直接推送会被 non-fast-forward 挡回。

五道闸门的实现：

| 闸门 | 任务 | 配置 |
|---|---|---|
| 文件行数 450（目标 400） | `verifyFileLength` | 根 `build.gradle.kts` |
| 颜色令牌 / 裸 dp | detekt `starveil.NoHardcodedColor` / `starveil.NoBareDp` | `config/detekt/detekt.yml` + `tools/detekt-rules` |
| 依赖方向 | `verifyModuleGraph` | 根 `build.gradle.kts` |
| 安全基线 | `verifySecurityBaseline` | 根 `build.gradle.kts` |
| 类/函数/复杂度 | detekt 内置规则集 | `config/detekt/detekt.yml` |

## 1. 模块与依赖方向（机器校验）

```
:app            应用壳：Application / MainActivity / NavHost / DI 容器 / Manifest
:feature:*      页面级功能（home / detail / player / rank / topic / live / pay / user / assistant，每个 feature 一个模块）
:core:designsystem  设计令牌 + 主题 + 原子组件
:core:data          仓库实现、本地存储、缓存
:core:network       Retrofit 接口、DTO、拦截器、Cookie 存储
:core:hongguo       红果 CENC 解密（纯 Kotlin，只依赖 :core:common）
:core:model         纯 Kotlin 领域模型
:core:common        纯 Kotlin 公共设施（AppResult、AppError、调度器抽象）
```

允许的依赖（**只有这些**）：

| 模块 | 允许依赖 |
|---|---|
| `:app` | 任意 `:feature:*`、任意 `:core:*` |
| `:feature:*` | `:core:designsystem`、`:core:data`、`:core:model`、`:core:common`、`:core:hongguo`（仅 player） |
| `:core:data` | `:core:network`、`:core:model`、`:core:common` |
| `:core:network` | `:core:model`、`:core:common` |
| `:core:hongguo` | `:core:common` |
| `:core:model` | `:core:common` |
| `:core:designsystem` | `:core:common` |
| `:core:common` | 无（除标准库与 coroutines） |

绝对禁止：

- `:core:*` 依赖 `:feature:*` 或 `:app`
- `:feature:A` 依赖 `:feature:B`（跨页面跳转靠导航，不靠模块依赖）
- `:core:model` 依赖 Android SDK、Retrofit、Compose
- 任何模块依赖 `:app`
- 环形依赖

## 2. 文件与函数规模（机器校验 + detekt）

| 项 | 上限 | 校验方式 |
|---|---|---|
| 单个 `.kt` 文件 | 目标 400；**>450 触发判断**（拆或豁免） | `verifyFileLength` + `config/file-size-exemptions.json` |
| 单个类 | 200 行 | detekt `LargeClass` |
| 单个函数 | 40 行 | detekt `LongMethod` |
| 参数个数 | 5 | detekt `LongParameterList` |
| 嵌套深度 | 3 | detekt `NestedBlockDepth` |
| 圈复杂度 | 10 | detekt `CyclomaticComplexMethod` |
| 单个 Compose `@Composable` | 80 行 | 人工评审（detekt 不识别 Composable） |

400 是目标，450 是**触发判断**，不是"必须拆"。为了行数把内聚单元切成 `Part2` / `Utils2`，会让一个不变量散落在两个文件里，比超限更难维护。

超过 450 时按顺序判断：

1. 是否有多个变更理由？有 → 拆。
2. 是否混了多层（UI + 网络 + 业务规则）？是 → 拆。
3. 是否是注册表 / 路由表 / 状态机 / 生成代码？是 → 倾向不拆。
4. 拆开后是否必须同时改两处才能保持不变量？是 → 不拆。
5. 只是多了一段注释 / 常量 / import？先压缩。

拆按**职责**切，不按行数切；禁止 `Part2`、`Misc`、`Utils2`。

不拆必须登记 `config/file-size-exemptions.json`：

```json
{
  "exemptions": [
    {
      "path": "starveil-server/frontend/admin/src/components/charts/GlobeRegions.tsx",
      "maxLines": 500,
      "reason": "cobe 地球：几何投影 + 拖拽 + 锚点标签 + 主题监听同属一个渲染单元，拆开要在两个文件间来回跳",
      "owner": "admin",
      "reviewBy": "2027-03-31"
    }
  ]
}
```

字段：`path`（仓库相对路径）、`maxLines`（当前行数 + 不超过 10% 余量）、`reason`、`owner`、`reviewBy`（≤ 6 个月）。

闸门行为：

- >450 且无豁免 → 失败，提示“拆分或登记豁免”。
- >豁免的 `maxLines` → 失败（豁免不是无限额度）。
- ≤450 但仍有豁免 → 失败（失效豁免必须删除）。
- `reviewBy` 过期 → 失败（重新判断）。
- 测试源码不计入；`@Suppress`、注释忽略、改扩展名都不算豁免。

同一套阈值与豁免文件适用于 `.kt` 主源码、`.swift` 主源码、`.go`、`.ts/.tsx`。detekt / SwiftLint 的类/函数/复杂度阈值仍是硬门槛，不受本机制影响。

## 3. 颜色与视觉令牌（机器校验）

两条 detekt 自定义规则（`:tools:detekt-rules`，ruleset id `starveil`）负责这一节：

- `NoHardcodedColor`：`Color(0x...)`、`Color(0x....toInt())`、`Color.Black` 这一组命名颜色、
  `android.graphics.Color.parseColor(...)`、`"#RRGGBB"` 字符串字面量，全部命中；
  **`Color.Transparent` 放行**——语义是"无背景"，不是颜色。
- `NoBareDp`：数值字面量直接接 `.dp`（`24.dp`、`1.5.dp`）命中；`Spacing.xl` /
  `IconSize.md` 这类令牌引用不算，`Spacing.xl + 4.dp` 里的 `4.dp` 照报。
- 颜色字面量与裸 dp **只允许**出现在
  `core/designsystem/src/main/kotlin/com/starveil/core/designsystem/token/` 下（两条规则按路径豁免该目录）；
  测试源码同样豁免（断言里的期望值不是页面上的设计常量）。
- 业务与页面代码只能用 `MaterialTheme.colorScheme.*` 或 `starveilExtraColors.*`；
  压在海报 / 视频画面上的纯白用 `starveilExtraColors.onImage`。
- 间距、圆角、字号、动效时长同样走令牌，见 `docs/design-system.md`。
  确实没有对应令牌的一次性尺寸，在 `Spacing` 里加语义化常量，别在页面里硬写。
- 禁止 `android.graphics.Color.parseColor`（后端下发色的场景用 token 包的 `parseArgbHexOrNull`）。
- 禁止在 `res/values/colors.xml` 里新增颜色（Android 侧仅保留启动主题必需项）。

## 4. 网络与数据契约

- 网络库只有 Retrofit + OkHttp + kotlinx.serialization。**禁止**再引入 xUtils、Volley、Fastjson、Gson、httpURLConnection 直连。
- DTO 只在 `:core:network`，以 `Dto` 结尾；领域模型只在 `:core:model`。
  两者之间必须有显式 `toDomain()` 映射，**不得让 DTO 直接进入 UI 层**。
- 后端契约固定：响应壳 `{code,msg,data}`，`code == 200` 为成功，其余归为 `AppError.Business`。
- 客户端接口强制 HMAC-SHA256 签名校验：`apikey = hex(HMAC-SHA256(secret, "<keytime>\n<UPPER_METHOD>\n<PATH>"))`、`keytime` 为秒级 UTC 时间戳（±300s 防重放窗口）；未签名、旧版 MD5、过期或跨接口重放一律 403 fail-closed。同源 Web 浏览器请求走 Origin/Referer/Sec-Fetch-Site 严格同源放行（严禁把签名密钥写进前端 JS）；第三方回调与公开 iOS 分发清单走显式白名单。Android 密钥经构建期 `STARVEIL_API_SIGNATURE_SECRET` / `starveil.apiSignatureSecret` 注入，禁止硬编码。
- base url 通过 `/api/` 前缀拼接，路径常量集中在一个文件，**禁止散落字符串字面量**。

## 5. 错误与状态

- 所有可能失败的调用返回 `AppResult<T>`，禁止向 UI 抛裸 `Exception`。
- UI 状态是不可变 data class，通过 `StateFlow<UiState>` 暴露。
- 一次性事件用 `Channel`/`SharedFlow`，不放进 `UiState`。
- 禁止 `System.exit`、`Runtime.getRuntime().exit`、静默吞异常（空 catch 必须有注释说明为何可忽略）。

## 6. 禁止清单（对照常见反模式）

| 禁止 | 原因 |
|---|---|
| 硬编码域名、密钥、签名口令、友盟/广告 SDK key | 域名与密钥全部内联在代码里，两端一致等于没有加密 |
| `usesCleartextTraffic=true`、`TrustAllCerts`、`handler.proceed()` | 中间人可改域名与配置 |
| WebView 开启 `addJavascriptInterface` + 文件访问 | 解析 WebView 全开（JS + 文件访问 + 混合内容） |
| 动态下发 base url 无校验 | 可被劫持到任意域名 |
| 第二套 UI 框架、第二套网络库、第二个播放器内核 | 曾见 4 套适配器 + 3 套网络 + 3 个播放内核并存 |
| 全局可变单例、静态 `var` | 配置文件式的一整排 static 字段 |
| `TODO()` / `NotImplementedError` 进主分支 | 编译能过、运行必崩 |
| 手写颜色/字号/间距 | 曾见 3457 处裸 dp、192 处裸色值 |

## 7. 测试要求

- `:core:model` 的规则函数必须有单元测试。
- `:core:network` 每个 DTO 必须有契约测试（MockWebServer + 真实响应 fixture），见 `docs/testing.md`。
- `:core:data` 用 fake remote 测仓库逻辑。
- ViewModel 用 `turbine` 测状态流。
- 新增解析规则（直链判定、试看判定、URL 归一化）必须带边界用例：空、null、非法格式。

## 8. 新增模块 / 新增页面的固定模板

新增 feature：

```
:feature:xxx
  build.gradle.kts        —— 只依赖 core 模块，不开新仓库
  src/main/kotlin/com/starveil/feature/xxx/
    XxxScreen.kt          —— 纯 UI，≤ 400 行
    XxxViewModel.kt       —— 状态 + 事件，≤ 200 行
    XxxUiState.kt         —— 不可变状态
    XxxNavigation.kt      —— 路由注册（供 :app 汇总）
  src/test/kotlin/...     —— ViewModel 测试
```

新增页面资源命名：`feature_xxx_` 前缀，避免与历史资源名 `item_card2` 这类重名撞车。

## 9. 列表页 / 详情页首帧快照（review 必查）

首帧走本地快照（stale-while-revalidate）：冷启动/进页面先铺上一次的内容，网络回来原地覆盖。
存储与策略集中在 `core:data` 的 `SnapshotStore` / `PageSnapshotStore`，**不要各页自己写文件**。
接入步骤与反例见 `PageSnapshotStore` 的类注释。review 时逐条对：

- [ ] 仓库成功分支写了快照，失败分支没写（失败不能覆盖上一次的好数据）
- [ ] 接口的 `cachedXxx()` 带默认实现（改完跑 `./gradlew check`，确认其它模块的 fake 没炸）
- [ ] ViewModel 初值走快照；刷新分支是 `isLoading = 当前没有内容`
- [ ] 首屏请求失败时保留已有内容，不跳整页错误态
- [ ] 快照里字段的语义变了 → `SnapshotStore.VERSION` 加一（旧文件自动失效，不写迁移代码）
- [ ] 涉及用户数据（收藏 / 历史 / 积分 / 提现）的页面：确认登录与登出会 `clearAll()`

首次访问没有快照时仍然要等网络，这是本地快照的固有边界：要连第一次都不转圈，
只能由后端下发预置数据或把内容打进 APK，客户端单方面做不到。
