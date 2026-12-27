# Postmortem 复盘索引

这里记录修过的 bug / 事故：现象、根因、修复、验证和教训。**修 bug 前先在这里搜一下**，避免重复踩坑；修完在 `postmortem/` 新增或更新一篇，并更新本表。

## 报告列表

| ID | 标题 | 严重级别 | 平台 | 日期 |
|----|------|---------|------|------|
| [001](./001-admin-stale-chunk-reload.md) | 后台发版后旧 chunk 404，页面自动刷新一次 | P2 | Web/后台 | 2026-12-11 |
| [002](./002-readme-android-quickstart.md) | README Android 快速开始命令目录名不存在且 JDK 版本与 CI 不一致 | P3 | Android / 文档 | 2026-12-27 |
| [003](./003-ios-player-interaction-fixes.md) | iOS 播放器加载态与交互异常修复 | P1 | iOS | 2026-12-23 |
| [004](./004-web-carousel-arrow-position.md) | Web 首页轮播箭头悬浮与居中位置调整 | P3 | Web | 2026-12-23 |
| [005](./005-admin-stale-chunk-reload.md) | 管理后台旧 chunk 404 自动刷新恢复 | P2 | 后台 | 2026-12-23 |
| [006](./006-csp-cloudflare-insights-beacon.md) | CSP 放行 Cloudflare Insights 上报 | P3 | 服务端 | 2026-12-23 |

## 怎么新增

- 手动：复制 `TEMPLATE.md` 为 `NNN-<english-slug>.md`（编号取当前最大 + 1），写完更新上面的索引表。
- 自动：打 `v*` tag 会触发 `.github/workflows/postmortem-generate.yml`，让 AI 把本版 fix 提交写成复盘并自动提 PR 合并；发版前可手动触发 `postmortem-check.yml`，让 AI 对照历史复盘检查回归风险。
- 自动修复：给 issue 打 `ai-fix` 标签会触发 `.github/workflows/issue-agent.yml`，由 omp 修复、跑闸门、写复盘并提 PR，CI 全绿后自动合并、升版打 tag；提交已带 `(postmortem NNN)` 时生成流程会跳过，不重复生成。
