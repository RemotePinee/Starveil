# Postmortem 复盘索引

这里记录修过的 bug / 事故：现象、根因、修复、验证和教训。**修 bug 前先在这里搜一下**，避免重复踩坑；修完在 `postmortem/` 新增或更新一篇，并更新本表。

## 报告列表

| ID | 标题 | 严重级别 | 平台 | 日期 |
|----|------|---------|------|------|
| [001](./001-admin-stale-chunk-reload.md) | 后台发版后旧 chunk 404，页面自动刷新一次 | P2 | Web/后台 | 2026-12-11 |
| [002](./002-readme-android-quickstart.md) | README Android 快速开始命令目录名不存在且 JDK 版本与 CI 不一致 | P3 | Android / 文档 | 2026-12-27 |

## 怎么新增

- 手动：复制 `TEMPLATE.md` 为 `NNN-<english-slug>.md`（编号取当前最大 + 1），写完更新上面的索引表。
- 自动：打 `v*` tag 会触发 `.github/workflows/postmortem-generate.yml`，让 AI 把本版 fix 提交写成复盘并自动提 PR 合并；发版前可手动触发 `postmortem-check.yml`，让 AI 对照历史复盘检查回归风险。
