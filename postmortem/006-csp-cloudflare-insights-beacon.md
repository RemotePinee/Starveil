# 006: CSP 放行 Cloudflare Insights 上报

日期：2026-12-23 · 平台：服务端 · 严重级别：P3 · 版本：—

## 现象

站点通过 Cloudflare 部署时，Cloudflare 边缘会自动注入 Web Analytics 的 `beacon.min.js`（来源为 `https://static.cloudflareinsights.com`）。由于 Nginx 安全头中的 CSP 仅配置 `script-src 'self'`，浏览器会拦截该脚本，控制台出现 CSP 报错，Cloudflare Insights 的 beacon 上报无法正常完成。

## 根因

`starveil-server/deploy/nginx-security-headers.conf` 中的 CSP 未放行 Cloudflare 自动注入的第三方脚本域名。站点启用 Cloudflare Web Analytics 后，边缘注入行为与现有 `script-src 'self'` 策略冲突，但 CSP 配置和注释未同步考虑这一场景。

## 修复

- `starveil-server/deploy/nginx-security-headers.conf`：将 `script-src` 从 `'self'` 调整为 `'self' https://static.cloudflareinsights.com`，放行 Cloudflare Insights 的 `beacon.min.js`。
- 同步补充注释，说明站点走 Cloudflare 时边缘会自动注入 Web Analytics 的 `beacon.min.js`，不放行会导致控制台刷 CSP 拦截错误。

## 验证

- 提交中未记录自动验证。
- 本次改动仅涉及 `starveil-server/deploy/nginx-security-headers.conf`；提交记录中未包含 `nginx -t`、CSP 控制台检查或 Cloudflare Insights 上报验证结果。

## 教训

- 启用 Cloudflare 等边缘代理的自动注入能力时，应同步检查并更新 CSP，避免浏览器拦截边缘注入脚本。
- 对第三方脚本域名应在 CSP 注释中记录来源与用途，便于后续安全评审时区分必要放行与遗留配置。
- CSP 变更应在真实 Cloudflare 环境下验证控制台无拦截错误，并确认目标统计上报正常；即使未执行，也应在提交说明中明确记录。

## 相关

- 提交：`feb1cc6`（fix(deploy): CSP 放行 Cloudflare Insights beacon）
- 文件：`starveil-server/deploy/nginx-security-headers.conf`
