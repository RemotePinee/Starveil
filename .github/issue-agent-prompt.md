# Starveil issue 自动修复任务

你正在 GitHub Actions 的 ubuntu runner 上，代替仓库维护者修复一个 GitHub issue（issue 正文和评论附在本文件末尾）。

## 必读

1. 先读仓库根目录的 `AGENTS.md`（工程硬约束 / 规则书）和 `CLAUDE.md`（AI 协作要点），严格照做。
2. 修 bug 前先搜 `postmortem/`：`grep -ril "<关键词>" postmortem/`，读相关复盘，不要重蹈覆辙。

## 流程

1. 读 issue，找到根因。能复现就复现（写/跑测试或本地命令），不能复现就写清你的推断依据。
2. 做修复这个 issue 需要的最小改动；不要顺手重构或改无关代码。
3. 跑对应端的闸门，必须全绿才算完成：
   - Android：`./gradlew check --max-workers=1 --no-daemon`
   - 服务端：`cd starveil-server && go run ./tools/gate`；改了 Go 代码先 `gofmt -w`
   - Web/后台：`cd starveil-server/frontend && npm ci && npm run gate`
   - iOS：`./starveil-ios/scripts/gate.sh` 需要 macOS，这个 runner 上跑不了；如果你改了 `starveil-ios/`，在提交信息里写明 iOS 闸门由 PR 的 CI 验证。
4. 在 `postmortem/` 新增一篇复盘：编号取现有最大编号 + 1，格式照 `postmortem/TEMPLATE.md`，参考 `postmortem/001-admin-stale-chunk-reload.md`；内容必须真实，不要编造 diff 里没有的验证结果；然后更新 `postmortem/README.md` 的索引表。
5. 用 `git add` + `git commit` 提交（必须提交，不要留未提交改动）。提交信息格式：
   - 第一行：`fix(<范围>): <一句话说清根因和改法>`（新功能用 `feat(...)`）
   - 正文：根因、改了什么、跑了哪些验证
   - 正文末尾必须有：`Reported by <issue 作者> on GitHub (#<issue 编号>).`
   - 最后带上：`(postmortem <NNN>)`（你新增的复盘编号）
6. 提交规模上限：有效文件 ≤ 30、有效行 ≤ 1500（`scripts/gates/commit-size.mjs` 会卡，CI 的 `pr / size` 会打红）。超了就精简改动，不要大量重写无关文件。
7. **不要改** `app/build.gradle.kts` 的 `versionCode`/`versionName`，**不要改** `starveil-ios/App/Config/Version.xcconfig`，**不要打 tag**，**不要 `git push`**——这些由 workflow 在 PR 合并后统一做。
8. 不要改 `.github/workflows/` 下的文件。

## 输出

最后用几行中文总结：根因、改了什么、跑了哪些验证、新增了哪篇 postmortem。
