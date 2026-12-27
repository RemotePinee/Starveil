# CLAUDE.md

本仓库的工程硬约束、模块依赖、闸门和禁止清单都在 [AGENTS.md](./AGENTS.md)（规则书，改代码前先读）。这里只列和 AI 协作最相关的几条。

## 修 bug 前

1. 先搜 `postmortem/`：`grep -ril "<关键词>" postmortem/`，读相关复盘，别重蹈覆辙。
2. 改完跑对应端闸门（全绿才算完成）：
   - Android：`./gradlew check`
   - iOS：`./starveil-ios/scripts/gate.sh`
   - 服务端：`cd starveil-server && go run ./tools/gate`
   - Web/后台：`cd starveil-server/frontend && npm run gate`
3. 修完在 `postmortem/` 新增或更新一篇复盘（格式见 `postmortem/TEMPLATE.md`，示例 `postmortem/001-admin-stale-chunk-reload.md`），并更新 `postmortem/README.md` 索引。

## 提交信息

- 开头 `fix(...): ...` 或 `feat(...): ...`，说清根因和改法。
- 来自 issue 的修复写 `Reported by <name> on GitHub (#N).`；写了复盘就在末尾带 `(postmortem NNN)`。

## 版本号

- Android：`app/build.gradle.kts` 的 `versionCode` / `versionName`
- iOS：`starveil-ios/App/Config/Version.xcconfig` 的 `MARKETING_VERSION` / `CURRENT_PROJECT_VERSION`
- 发版/部署前可手动跑 GitHub Actions 的 `postmortem / check`，让 AI 对照历史复盘检查回归风险；打 `v*` tag 后 `postmortem / generate` 会自动生成复盘 PR 并合并。
