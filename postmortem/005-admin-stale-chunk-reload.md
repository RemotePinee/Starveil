# 005: 管理后台旧 chunk 404 自动刷新恢复

日期：2026-12-23 · 平台：后台 · 严重级别：P2 · 版本：—

## 现象

管理后台发版后，仍停留在旧 `index.html` 的页面在点击导航或触发懒加载路由时，会去请求旧内容哈希的 chunk，服务器上已无对应文件而返回 404：

- 路由级懒加载失败会落到后台根路由错误页（`AdminError`），页面只显示「页面加载失败」，用户需要手动刷新才能恢复。
- Vite 预加载下一屏失败时会抛出 `vite:preloadError`，此前无人监听，表现为静默失败或直接进入错误页。
- 错误页原有的 `reset()` 重试无法解决该问题：旧的 `index.html` 仍然引用旧的 chunk 哈希，重试只会再次 404。

## 根因

- 管理后台使用带内容哈希的按需加载 chunk，发版后旧哈希文件不再存在于服务器上，而用户浏览器里缓存的仍是旧的 `index.html`，两者版本错配。
- 前端此前没有任何针对「旧 chunk 取不到」这一特定失败模式的恢复逻辑，错误页只提供人工重试出口。
- 未监听 Vite 的 `vite:preloadError` 事件，预加载失败无法被捕获并转为一次刷新。

## 修复

提交 `8681104`（fix(admin): 发版后旧 chunk 404 时自动刷新一次）：

- `starveil-server/frontend/admin/src/components/shell/AdminError.tsx`：
  - 新增 `useEffect`，根据 `error` 拼接 `name: message` 文本，用 `CHUNK_FAILURE` 正则（`dynamically imported module` / `Importing a module script failed` / `ChunkLoadError` / `Loading chunk \d+ failed`）判断是否属于旧 chunk 取不到。
  - 命中时以 `sessionStorage` 键 `starveil-admin-chunk-reload` 做一次性标记，随后 `window.location.reload()` 拉取新 `index.html`；标记已存在则不再刷新，避免服务器真故障时陷入刷新死循环。
  - 组件签名由 `({ reset })` 改为 `({ error, reset })`，保留原有的不展示堆栈/原始异常文本的约定。
- `starveil-server/frontend/admin/src/main.tsx`：
  - 启动时注册 `vite:preloadError` 监听，`event.preventDefault()` 后用同一 `sessionStorage` 键做一次性保护并 `window.location.reload()`。

## 验证

- 未记录自动验证；本次提交的 diff 中不包含测试用例，也未记录手动验证步骤或复现/回归结果。
- 未运行管理后台的构建或端到端检查记录。

## 教训

- 一次性刷新标记位目前在两处以硬编码字符串 `starveil-admin-chunk-reload` 重复出现（`AdminError.tsx` 的 `RELOAD_KEY` 与 `main.tsx` 的字面量），应抽到单一模块常量，避免后续改名时两处漂移导致去重失效。
- 标记位只在刷新前写入、未在页面成功加载后清除，同一浏览器会话内第二次发版将不再自动恢复，建议在应用成功挂载后清理该键。
- 对「旧资源 404」这类发版期故障，除了客户端自愈，还应评估静态资源保留窗口/发版清理策略，并考虑在 chunk 失败时提示用户而非只做静默刷新。
- 该类恢复逻辑应补充可验证手段（构造 chunk 加载失败或预加载失败场景），本次提交未留下任何验证记录。

## 相关

- 提交：`8681104`（fix(admin): 发版后旧 chunk 404 时自动刷新一次，2026-12-23）
- 文件：`starveil-server/frontend/admin/src/components/shell/AdminError.tsx`、`starveil-server/frontend/admin/src/main.tsx`
