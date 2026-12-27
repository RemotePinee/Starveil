# 003: iOS 播放器加载态与交互异常修复

日期：2026-12-23 · 平台：iOS · 严重级别：P1 · 版本：—

## 现象

提交 `97ea672` 修复前，iOS 横屏播放器存在三类交互/加载态问题：

- 缓冲/加载期间，中心播放按钮仍显示播放/暂停图标，没有加载反馈；错误态下中心控制仍可能出现。
- 控制层按钮（返回、投屏、播放/暂停、快进/快退、选集、弹幕、倍速等）点击无响应或命中不稳定。
- 触屏或长按操作会误触发 2× 倍速，尤其发生在按钮附近或刚触摸时。

## 根因

- 播放器底层手势与控制层按钮存在竞争：原实现依赖 SwiftUI `onLongPressGesture` 承接播放器手势，与上层按钮命中区域重叠，长按识别器会抢占按钮事件；触屏瞬间也可能被识别为倍速长按，导致按钮失效和误触发 2× 倍速。
- 按钮命中区域与玻璃效果层叠顺序不一致：部分按钮先设置 `.contentShape(...)` 再应用 `.starveilGlassCircle` / `.starveilGlassCapsule`，玻璃效果后置导致命中测试区域与视觉层不一致；同时 `glassEffect` 的 `interactive` 行为在圆形、胶囊和 clear 场景下不统一，按钮可点击区域不稳定。
- 加载态未纳入中心控制逻辑：中心按钮仅根据 `isPlaying` 渲染播放/暂停图标，未在 `isBuffering` 时展示加载态；错误态也未屏蔽中心控制。
- 长按倍速缺少明确的按压时长、移动容差和取消清理：禁用或销毁手势面时未统一通知结束倍速。

## 修复

- 新增 `PlayerGestureSurfaceView.swift`：用 `UIViewRepresentable` 承载独立 UIKit 手势面，严格垫在控制层按钮之下；单击、双击、长按分别使用 `UITapGestureRecognizer` / `UILongPressGestureRecognizer`，并设置 `singleTap.require(toFail: doubleTap)`、长按 `minimumPressDuration = 0.45`、`allowableMovement = 24`；禁用或销毁时取消倍速并回调结束状态，避免 SwiftUI 手势抢占按钮事件和触屏误触发。
- `PlayerChromeOverlay.swift`：中心控制仅在 `errorMessage == nil` 时显示；`isBuffering` 时中心按钮显示 `ProgressView`，并补充无障碍标签；各按钮增加 `contentShape` 并调整到玻璃效果之后；按钮玻璃显式设置 `interactive: true`。
- `StarveilGlass.swift`：`starveilGlassCircle` 增加 `interactive` 参数（默认 `true`）；`starveilGlassCapsule` 增加 `interactive: Bool?`，默认 clear 非交互、regular 交互，统一控制 `glassEffect` 是否 interactive。
- `PlayerStageView.swift`、`PlayerViewModel+Actions.swift`、`PlayerViewModel.swift`：同步接入新手势面与倍速状态处理；`PlayerEngineTests.swift` 随提交更新。

## 验证

- 提交 `97ea672` 的提交信息未记录自动验证结果。
- 本次复盘未记录 iOS 播放器手势、加载态和按钮命中的模拟器/真机回归结果；提交中涉及 `PlayerEngineTests.swift` 的改动也未见测试执行记录。

## 教训

- 播放器手势层与按钮层应物理分层，避免 SwiftUI 手势与按钮点击竞争；长按倍速必须设置最小按压时长、移动容差，并在禁用/销毁时清理状态。
- 可点击控件应统一在玻璃效果之后设置 `contentShape`，并明确 `glassEffect` 的 `interactive` 语义，避免视觉层与命中区域不一致。
- 加载态应纳入播放器状态机，区分缓冲、播放、暂停和错误态；错误态应屏蔽中心控制。
- 交互修复需覆盖横竖屏、按钮密集区和真机/模拟器回归，并记录测试执行结果。

## 相关

- 提交：`97ea672` fix(ios): 优化横屏播放器加载态并修复按钮失效与触屏误触发 2x 倍速
- 文件：`starveil-ios/Packages/StarveilCore/Sources/CoreDesignSystem/Components/StarveilGlass.swift`、`starveil-ios/Packages/StarveilFeatures/Sources/FeaturePlayer/PlayerChromeOverlay.swift`、`starveil-ios/Packages/StarveilFeatures/Sources/FeaturePlayer/PlayerGestureSurfaceView.swift`、`starveil-ios/Packages/StarveilFeatures/Sources/FeaturePlayer/PlayerStageView.swift`、`starveil-ios/Packages/StarveilFeatures/Sources/FeaturePlayer/PlayerViewModel+Actions.swift`、`starveil-ios/Packages/StarveilFeatures/Sources/FeaturePlayer/PlayerViewModel.swift`、`starveil-ios/Tests/FeaturePlayerTests/PlayerEngineTests.swift`
