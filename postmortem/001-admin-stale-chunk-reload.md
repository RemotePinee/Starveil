# 001: 后台发版后旧 chunk 404，页面自动刷新一次

日期：2026-12-11 · 平台：Web/后台 · 严重级别：P2 · 版本：—

## 现象

运营后台在发版后偶发「页面加载失败」：用户停在旧页面里点导航（懒加载下一屏）时，旧的 JS chunk 已经随新版本被删除，请求 404，页面直接掉进错误页，只能手动刷新。

## 根因

- 前端按版本哈希生成 chunk（`dist/admin/assets/*`），每次部署生成新的 release 目录并原子切 `current` 软链；旧 release 清理后旧哈希 chunk 不再存在。
- 页面还停在旧的 `index.html` 时，`React.lazy` 动态 import 会去请求旧 chunk，Vite 预加载失败抛 `vite:preloadError`，路由错误边界 `AdminError` 也会收到 `dynamically imported module` 一类错误。
- 之前没有针对这类「chunk 取不到」做处理，错误边界只能展示错误页。

## 修复

- `starveil-server/frontend/admin/src/main.tsx`：监听 `vite:preloadError`，`preventDefault()` 后刷新一次拿到新 `index.html`。
- `starveil-server/frontend/admin/src/components/shell/AdminError.tsx`：错误边界识别 chunk 加载失败（`dynamically imported module`、`Importing a module script failed`、`ChunkLoadError`、`Loading chunk N failed`），命中时刷新一次。
- 两处都用 `sessionStorage` 键 `starveil-admin-chunk-reload` 去重：同一次会话只自动刷新一次，避免服务器真的不可用时陷入刷新死循环。

## 验证

- 提交时未记录自动验证；逻辑按 `sessionStorage` 单次标记 + 错误类型白名单控制，断网/服务器故障时最多刷新一次。

## 教训

- 发版会删除旧 release 的哈希资源：任何懒加载失败都要考虑「旧 chunk 已不存在」这一类，错误页/预加载失败要能自愈一次。
- 自动刷新必须有去重标记，不能无条件 reload。

## 相关

- 提交：`8681104`
- 文件：`starveil-server/frontend/admin/src/components/shell/AdminError.tsx`、`starveil-server/frontend/admin/src/main.tsx`
