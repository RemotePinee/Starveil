# 工程加固计划：审计缺口与验收口径

> 来源：2026-11-23 对全仓的一次外部审计（19 条），逐条核实到代码级。
> 本文只记录**核实后仍然成立的缺口**，以及**判定为误判/设计取舍的条目及其理由**——
> 后者同样重要：没有记录，同一批条目会在下一次审计里被重新提一遍。
>
> 核实方法：每条都打开对应文件确认，不采信审计报告的转述。报告里给的行号与实际有偏移，
> 本文的行号一律以当前 `main` 为准。`./gradlew check` 全绿（2m15s），Go 侧 `go run ./tools/gate` 全绿。

---

## 1. 已修（本轮）

### 1.1 首页「重试」按钮点了没反应

`HomeActions.kt:23-25` 自己写着契约：

> `onRetry` / `onRefresh` 分开：错误态的重试会先落回 Loading 骨架，下拉刷新只更新内容。

但 `HomeScreen.kt:77-78` 两个都接 `viewModel::refresh`。而 `HomeViewModel.refresh() = load(refreshing = true)`，
`load` 的 refreshing 分支只对 `HomeUiState.Content` 生效：

```kotlin
if (refreshing) {
    _state.update { current ->
        if (current is HomeUiState.Content) current.copy(isRefreshing = true) else current
    }
} else if (_state.value !is HomeUiState.Content) {
    _state.value = HomeUiState.Loading()
}
```

错误态不是 `Content`，所以点「重试」界面一个像素都不变，请求照发；用户会反复点，
每点一次并发起一份新请求。

**修法**：`HomeViewModel` 加 `retry() = load(refreshing = false)`（非 Content 时打回 Loading），
`HomeScreen` 接线改 `onRetry = viewModel::retry`。

**验收**：断网 → 首页进错误态 → 点重试 → 立刻看到骨架屏，再回到错误态。

### 1.2 清理图片缓存主线程删文件

`ProfileSections.kt:113` 的 `onClick` 同步调 `clearImageCache`，里面 `diskCache?.clear()`
会遍历缓存目录。同一个组件的第 97 行还有一处没人提的主线程 IO：

```kotlin
var cacheText by remember { mutableStateOf(imageCacheText(context)) }   // 组合期读盘
```

**修法**：首帧先显示 `PLACEHOLDER`，用 `LaunchedEffect` + `Dispatchers.IO` 异步填；
清理动作包进 `rememberCoroutineScope().launch { withContext(Dispatchers.IO) { … } }`。

**验收**：缓存攒到几百 MB 后点「清理」，界面不冻结；进「我的」页首帧不因读缓存大小而迟滞。

---

## 2. 待办缺口

按「风险 × 改动成本」排序。每条给出改哪里、怎么验收，不写泛泛的「建议加强」。

### P1-A `@Suppress` 能直接关掉类规模闸门，而文档承诺的替代方案不存在

`config/detekt/detekt.yml:6` 写着：

> 禁止用 @Suppress 绕过：确需例外时写进 `config/detekt/baseline.xml` 并在 PR 里说明理由。

但 `build.gradle.kts` 从未设置 detekt baseline，`config/detekt/baseline.xml` 也不存在。
实际生效的旁路只有裸注解：`HomeViewModel.kt:49` 的 `@Suppress("LargeClass")`（类体 274 行，阈值 200）。

**两条路，选一条，不要保持现状**：

- 收紧（推荐）：在 `tools/detekt-rules` 加一条 `starveil.NoBareSuppress`，命中 `@Suppress` 即报，
  例外必须在同一行带理由注释（复用安全基线那套 `security-baseline-allow:` 的写法）。
- 放宽：删掉 `detekt.yml:6` 那句话，并在 `AGENTS.md` 第 2 节写明「允许 @Suppress，
  但 PR 里必须说明」。**文档承诺了机制却不实现，比不做更坏**——下一个人会照着文档找 baseline 而找不到。

**验收**：`./gradlew detekt` 对新增的裸 `@Suppress` 报错；现有 14 处逐个补理由或改成别的写法。

### P1-B 安全基线不扫 TypeScript 与 Go

`build.gradle.kts:258`：

```kotlin
val scannedExtensions = setOf("kt", "java", "xml", "kts", "properties", "toml")
```

注释说「Go 服务端由 starveil-server/tools/gate 自己扫」，但实测 `tools/gate/main.go` 里
没有任何密钥/明文 URL 规则（grep `secret|password|apikey|token` 零命中）。
`starveil-server/admin`（TS/TSX）同样不在任何闸门视野内。

**修法**：
1. 把 `ts`、`tsx` 加进 `scannedExtensions`；
2. 在 `tools/gate` 里加一份与 Android 侧同源的 `forbiddenSnippets` / `forbiddenPatterns`，
   覆盖 `password|apikey|secret|token = "…"`、`http://` 明文地址、`Log.` 之外的裸 print。

**验收**：在 `admin/src` 里随手写一行 `const apiKey = "abcdef"`，`./gradlew check` 变红；
在 Go 里写一行 `password := "hunter2"`，`go run ./tools/gate` 变红。

### P1-C 权限白名单看不到 AAR 合并进来的权限

`build.gradle.kts:334` 只 grep 源码里的 `AndroidManifest.xml`。广告 SDK（TopOn / TradPlus）
这类 AAR 常在自身的 manifest 里声明 `READ_PHONE_STATE`、`ACCESS_FINE_LOCATION`，
合并进 APK 后闸门仍是绿的。

**修法**：闸门改为读 `app/build/intermediates/merged_manifest/<variant>/AndroidManifest.xml`，
保留源码 manifest 那一遍（早失败），合并产物作为第二道。注意这会把闸门绑到某个 build variant——
要么让 `verifySecurityBaseline` `dependsOn` 一个 manifest 生成任务，要么在 CI 里单独跑一遍。

**验收**：临时给某个 AAR 加一条 `READ_PHONE_STATE`，闸门报「未在白名单内」。
同时确认 `app` 当前白名单 10 条在合并产物里精确对应，没有多余项。

### P2-A Go 侧没有分层：handler 直接吃 repo 结构体

实测：**24 个** `internal/transport/handlers/*.go` import 了 `internal/repo/mysql`，
**27 个** `internal/service/*.go` 用 mysql 类型声明接口（如 `TopByHeat(...) ([]mysql.RankRow, error)`、
`AddDanmaku(ctx, in mysql.DanmakuSend)`）。

后果是改一个 DB 列，JSON 契约与 Android 的 DTO 同时变，中间没有一层能拦；handler 单测必须拖上 repo 包。

**修法（渐进，不要一次全改）**：
1. 先给**对外接口**定义 `internal/domain/*` 的响应类型（榜单、内容、订单三条线优先）；
2. service 的返回类型从 `mysql.X` 换成 domain 类型，映射放在 repo 边界；
3. 入参侧（`AddDanmaku` 这类）同理，`mysql.DanmakuSend` 换成 service 自己的请求类型。

**验收**：`grep -l "repo/mysql" internal/transport/handlers/*.go` 数量降到 0；
`internal/service` 里 mysql 类型只剩 repo 实现所在文件。

### P2-B 四份独立的 ExoPlayer 生命周期

```
feature/player/.../Media3Player.kt:74              Media3Player（长剧/短剧）
feature/live/.../LivePlayer.kt:67                  LivePlayer
feature/live/.../LiveFullscreenPlayer.kt:116       LiveFullscreenPlayer
app/.../ads/RewardVideoOverlay.kt:293              RewardVideoOverlay
```

缓冲档位、错误码映射、释放时机的任何修复都要改四遍；同一个流在直播页与播放页表现不一致时无法定位。

**修法**：抽一个最小的 `ExoPlayerFactory`（或用例化 `Media3Player`，只保留差异化的
`LoadControl` 与错误映射），四个调用点改成走工厂。不要为了统一而统一渲染层——
`Media3Player` 自己那套 Surface/Frame 状态机保留。

**验收**：全仓 `ExoPlayer.Builder(` 只剩工厂内一处；四个场景的缓冲/错误文案由同一张表产生。

### P2-C 没有覆盖率工具

CI 只有 `.github/workflows/android.yml` 的 `./gradlew check`，全仓无 jacoco/kover。
把现有测试删光或留空，check 依然绿。当前实际覆盖：`app` 模块 68 个 main 源文件对应 5 个测试文件；
`core:common` 7 个 main 文件 0 测试。

**修法**：接 Kover，先**只统计不设门槛**跑两周，拿到基线（按模块的 line coverage），
再对 `:core:model`、`:core:data` 设增量门槛（例如新增代码行覆盖 ≥ 60%）。
不要一上来设全仓阈值——那只会被用 `@Suppress` 或排除配置绕过去。

**验收**：CI 产物里能看到逐模块覆盖率报告；新增一个无测试的 `:core:model` 规则函数会让检查变红。

### P3-A 首页快照在主线程读盘

`HomeSnapshotStore.loaded() → readFromDisk()` 是同步的，首次读盘发生在
`HomeViewModel` 构造期（主线程）。影响有限——只有一个 JSON、有内存缓存且只读一次——
但确实是主线程 IO。

**修法**：`readFromDisk` 改成在 `Dispatchers.IO` 上跑，构造期先给空快照，
首帧铺完后再用异步结果覆盖（与 §1.2 同一套处理方式）。

### P3-B KDoc 反向引用断链

`core/data/.../HomeSnapshotStore.kt:44` 引用 `[com.starveil.feature.home.HomeViewModel]`，
而 `:core:data` 不依赖 `:feature:home`（依赖矩阵见 `build.gradle.kts:139`），链接解析不了。

**修法**：改成纯文本「首页 ViewModel」。**验收**：`./gradlew dokkaHtml` 无 unresolved 警告（若接 Dokka）。

### P3-C detekt 规则的浮点旁路

- `NoBareDp` 只认 `24.dp`（`NUMERIC_LITERAL = \d+(\.\d+)?`），`24f.dp` 与 `Dp(24f)` 不命中。
  规则注释说明这是**有意**的（`1f` 不是 dp 的正常写法），保留。
- `NoHardcodedColor` 不看 `Color(1f, 0f, 0f)` 这类浮点构造。

当前仓库没有这类写法。**建议**：只在 `NoHardcodedColor` 补 `KtCallExpression` 的浮点三参分支，
`NoBareDp` 维持现状并在注释里写明「`24f.dp` 不作为检查目标」——避免以后有人当漏检来修。

### P3-D 依赖闸门不区分 `api()` 与 `implementation()`

`build.gradle.kts:177` 的 `projectRef` 只抓 `project(":x")`，不看依赖声明用的是哪个配置。
把 `implementation(project(":core:network"))` 改成 `api(...)` 后，传递可见性立刻扩大。

当前没有滥用，且 `target` 仍受 allowed 集合约束，能泄漏的只有 core 之间的传递。

**修法（低成本）**：正则带上配置前缀，对 `api(project(...))` 单独报一条
「core 之间的传递依赖需要显式登记」；feature 层直接禁止 `api(project(...))`。

---

## 3. 判定为「不是问题」的条目

记录理由，避免下一次审计重复讨论。

| 审计条目 | 判定 |
|---|---|
| Composable 全部豁免 `LongMethod` | **设计取舍**。Compose 组件天然是长函数（一个页面一块 UI），40 行阈值对它们不适用。全仓超 70 行的只有 4 个，其中 `StarveilNavHost.kt:117`（221 行）确实该拆——但那是单点重构，不是闸门失效 |
| detekt 对 `core:data` 豁免 `TooGenericExceptionCaught` | **正确豁免**。该层职责就是「把任意异常收敛成 `AppError`」（`detekt.yml:97` 注释），不 catch 全部反而写不出来 |
| CSS 豁免把上限抬到 650 | **误判**。`config/file-size-exemptions.json` 是 AGENTS.md 第 2 节设计的正规豁免机制，带 `reason`/`owner`/`reviewBy`，不是绕过 |
| 组合期写 `MutableState`（`AppShell.kt:156`、`ShortPlayScreen.kt:119`） | **有意的 workaround**，两处注释都解释了在避免什么（dock padding 抖动、分类数据源切换闪断）。多一次重组换掉一次可见跳变，划算 |
| `security-baseline-allow:` 不校验理由 | **弱治理，不是漏洞**。它只跳过该行的禁片段/禁模式，权限白名单照查（`build.gradle.kts:314` 注释写明）；14 处全部可 grep 审计。若要收紧，见 P1-A 的同款做法 |
| `AppContainer` 442 行、含登录流程 | **可维护性，不是缺陷**。加页面要改三处是导航层的既有约定，与容器大小无直接关系 |
| `NoBareDp` 漏 `24f.dp` | **有意**，见 P3-C |

---

## 4. 建议的执行顺序

1. **P1-A**（半天）：先把「文档承诺 vs 实际机制」对齐，否则后面所有闸门都不可信。
2. **P1-B + P1-C**（一到两天）：补上 TS/Go 与合并 manifest 两条覆盖，安全基线才有意义。
3. **P2-C**（一天，然后等两周基线）：覆盖率必须早接，越晚接基线越难看。
4. **P2-A / P2-B**（各两到三天，可并行）：架构类，不阻塞功能开发，但拖越久改起来越贵。
5. **P3-\***（零散，随手做）：都是单点，遇到就顺手改掉。

P1 全部完成后，本文档的 §2 应只剩 P2/P3；那时把已完成的条目移到 §1，
并在这里留一行「最后核对日期」。
