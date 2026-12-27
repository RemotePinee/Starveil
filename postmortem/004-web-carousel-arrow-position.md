# 004: Web 首页轮播箭头悬浮与居中位置调整

日期：2026-12-23 · 平台：Web · 严重级别：P3 · 版本：—

## 现象

Web 首页 Hero 轮播的左右切换箭头存在两个问题：

- **常驻显示**：`.sf-hero-arrow` 没有显隐控制，箭头始终可见，悬浮在首页主视觉上抢视线。
- **垂直位置偏移**：箭头 `top` 由 `clamp(96px, 50%, calc(100% - 316px))` 决定。当窗口窄矮、Hero 高度不足时，`50%` 会落到区间之外，被夹到 `96px` 下限或 `calc(100% - 316px)` 上限，不再保持垂直居中，并可能压住「精选推荐」标签与底部文案块。原注释也写明「仅在窗口窄矮（Hero < 632px）时温和上避」。常规桌面尺寸下 `50%` 在区间内，表现正常。

## 根因

`starveil-server/frontend/src/shared/styles/cinema-home.css` 中 `.sf-hero-arrow` 的样式有两处设计问题：

- 定位把三种约束（避开 76px 顶栏、保持垂直居中、避让底部约 320px 的文案块）压进了一个 `clamp()`。`clamp()` 的语义是「夹紧到区间」，一旦中值 `50%` 越界，居中语义就丢失，箭头被固定到边界值，矮屏下视觉中心偏移。
- 箭头默认 `opacity: 1`、无 `pointer-events` 控制，也没有 hover/focus 显隐规则，因此永远显示在画面上。

## 修复

提交 `384d74a` 修改 `starveil-server/frontend/src/shared/styles/cinema-home.css`：

- 定位改为 `top: max(56px, min(50%, calc(100% - 320px)))`：正常高度取 `50%` 保持垂直居中；只有 Hero 矮到 `50%` 会压住底部文案块时改取 `calc(100% - 320px)`（文案块上沿再往上 20px）；`56px` 作为极矮时的下限，避免箭头顶出画面。
- `.sf-hero-arrow` 增加 `opacity: 0; pointer-events: none;`，`transition` 增加 `opacity 0.18s ease`，平时不显示。
- 新增 `.sf-hero:hover .sf-hero-arrow, .sf-hero:focus-within .sf-hero-arrow { opacity: 1; pointer-events: auto; }`：鼠标进入 Hero 整块区域时浮现，键盘聚焦时同样可见。
- 新增 `@media (hover: none) { .sf-hero-arrow { opacity: 1; pointer-events: auto; } }`：触屏设备无 hover，直接常显以保证可点击。

## 验证

未记录自动验证。本次改动仅涉及 CSS 视觉样式，提交与 diff 中未见浏览器手动验证、截图对比或前端构建/lint 记录；hover 显隐、键盘 focus 可见性、`@media (hover: none)` 触屏分支均无实测记录。

## 教训

- 布局约束不要硬塞进单个 `clamp()`：当需要「优先取 A，越界时取 B，并保底」时，用 `min`/`max` 组合并显式写出下限，否则会丢失居中等语义。
- 用「默认隐藏 + hover 显」提升画面干净度时，必须同时覆盖键盘（`:focus-within`）与触屏（`@media (hover: none)`）路径，否则会出现「看不见也点不到」的可达性回归。
- 纯视觉改动也应有验证记录：至少覆盖窄矮/常规/触屏三种形态的截图或手动检查；本次无记录，未做回溯补造。
- 魔法数（320px 文案块、56px 下限、76px 顶栏）应在注释中标注来源，文案块高度调整时需同步更新。

## 相关

- 提交：`384d74a`（2026-12-23 13:36:10 +0800）fix(web): 轮播箭头改为悬浮出现，位置回到垂直居中
- 文件：`starveil-server/frontend/src/shared/styles/cinema-home.css`
- 关联选择器：`.sf-hero-arrow`、`.sf-hero:hover`、`.sf-hero:focus-within`、`@media (hover: none)`
