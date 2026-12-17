## 改了什么

## 影响范围

- [ ] Android 客户端
- [ ] iOS 客户端（`starveil-ios/`）
- [ ] 服务端（`starveil-server/`）
- [ ] Web 与后台（`starveil-server/frontend/`）
- [ ] 文档

## 契约变化

- [ ] 没有改接口契约
- [ ] 改了契约 —— 客户端与服务端已在同一个 PR 里同步（写明改了哪些字段）

## 自检

改了 Android 客户端：

- [ ] `./gradlew check` 全绿（编译 + 单测 + Lint + detekt + 四道闸门）

改了 iOS 客户端：

- [ ] `./starveil-ios/scripts/gate.sh` 全绿（SwiftLint + `StarveilGate` + `swift test` + `xcodebuild`）

改了服务端：

- [ ] `go run ./tools/gate` 通过
- [ ] `golangci-lint run ./...` 通过

改了 Web/后台：

- [ ] `cd starveil-server/frontend && npm run gate` 通过

都适用：

- [ ] 没有新增 `TODO()` / `NotImplementedError`
- [ ] 没有硬编码颜色、域名、密钥
- [ ] 没有新增权限（新增须同步 `docs/security.md` 第 6 节和闸门白名单）
- [ ] 快照相关改动：仓库成功分支写快照、失败不写；`cachedXxx()` 带默认实现
- [ ] PR 有效规模 ≤ 30 文件且 ≤ 1500 行（锁文件自动排除；确需超出须在下方「说明」写明不可拆分理由并由维护者加 `large-pr` 标签）

## 说明

（设计取舍、为什么不选另一种做法、评审时该重点看哪里）
