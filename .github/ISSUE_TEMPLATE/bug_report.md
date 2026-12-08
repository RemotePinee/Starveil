---
name: Bug 报告
about: 客户端、Web/后台或服务端的行为和预期不一致
title: '[bug] '
labels: bug
---

## 期望行为

## 实际行为

## 复现步骤

1.
2.
3.

## 环境

- 端：Android 客户端 / iOS 客户端 / Web 前端 / 运营后台 / 服务端 / 多端
- 客户端版本（Android 看 `app/build.gradle.kts` 的 `versionName`，iOS 看设置页或 `Info.plist`）：
- 系统版本 / 机型（Android 或 iOS）：
- 服务端版本（`git rev-parse --short HEAD`）：
- 站点环境：Go 版本 / MySQL 版本 / Redis 版本；Web 另附 Node 版本
- 部署方式：本地 `go run` / systemd / Docker

## 证据

- 报错文本（贴原文，不要只写"报错了"）
- 改了 Android 客户端时：`./gradlew check` 是否全绿
- 改了 iOS 客户端时：`./starveil-ios/scripts/gate.sh` 是否全绿
- 改了服务端时：`go run ./tools/gate` 与 `golangci-lint run ./...` 是否通过
- 改了 Web/后台时：`cd starveil-server/frontend && npm run gate` 是否通过
- 截图或录屏（如有）

## 不受理的请求

以下内容不要提 issue，见 [DISCLAIMER.md](../../DISCLAIMER.md)：

- 具体采集源配置、片源对接、解析规则
- 防封、绕过高防、规避权利人检测
- 索取可运营的内容源或测试站点
