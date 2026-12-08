---
title: 设置与系统
kind: howto
description: 设置入口与保存规则、管理员账号与两步验证、版本下发、上传；问「设置在哪、权限怎么配、版本怎么发」时用。
---

# 设置与系统

后台「系统 → 设置」是唯一的站点配置入口，所有项按组排列；保存是整组提交，敏感项留空表示不修改。
每个字段的语义见 `settings.generated.md`（由设置 schema 自动生成），这里只讲入口与规则。

## 管理员与登录

入口：系统 → 管理员。

管理员账号分角色，新增账号后需要本人登录改密码。两步验证在「当前账号」里开启：扫码绑定后保存恢复码，关闭需要输入当前口令。

## 版本管理

入口：系统 → 版本。

支持 **Android** 与 **iOS** 双平台在线更新配置（版本号、版本名、下载地址、更新说明、是否强制，支持填写 `.apk` / `.ipa` 直链自动识别版本号与 SHA-256）。客户端通过 `GET /api/v1.main/version?platform=android|ios` 拉取各自平台最新已发布版本并比对本地版本号：

- **Android**：要求公网 HTTPS `.apk` 直链与 64 位小写 SHA-256。
- **iOS**：支持三种分发模式——**开源软件源 / 未签名 IPA**（自动生成 `/api/v1.main/iosSource.json`，适配 TrollStore / Feather / SideStore / AltStore / 轻松签）、**证书站分发页**（如 UDID 证书站页面，Safari 打开）、**企业签 / 超级签 / Ad-Hoc OTA**（填 HTTPS `.ipa` 自动生成 `/api/v1.main/iosManifest.plist` 并输出 `itms-services://`，或直接填 `itms-services://`）。

## 上传

所有图片、视频走统一的「上传」接口，落盘到 uploads 目录并由服务端生成访问路径。不要手填外链图片地址：外链失效时首页会整块空白。
