# Starveil Web 前端架构（工业级）

> 状态：定稿。范围：`starveil-server/frontend`，一个 package 同时承载 C 端与后台。
> 配套实施计划见 [web-plan.md](./web-plan.md)。

---

## 1. 原则

一个 package 不等于一锅粥。工业级的核心是**模块化单体 + 依赖方向可执行校验**：

- 只有一个构建产物、一份 lockfile、一次部署；
- web 与 admin 是两组路由、两套鉴权 Provider，但共享 `shared/` 内核；
- 依赖只能单向：`app → routes → features/admin → shared`；
- 所有边界由工具检查，不靠 review 记忆。

不做：微前端、第二个 UI 框架、第二个请求库、GraphQL。

---

## 2. 目录

```
frontend/
  package.json
  vite.config.ts
  index.html
  src/
    app/                 # 组合根：Provider、router、QueryClient、错误边界
    routes/
      web/               # C 端路由声明（薄）
      admin/             # 后台路由声明（全部 lazy）
    features/            # C 端业务模块
      vod/ player/ account/ pay/ danmaku/ live/ ...
    admin/               # 后台业务模块
      home/ vods/ orders/ users/ settings/ ...
    shared/
      api/               # fetch 封装、错误壳、query key 工厂
      ui/                # Button/Table/EmptyState 等原子组件
      auth/              # 会话类型与守卫原语
      lib/               # 纯函数
      styles/            # tokens.css、tailwind 入口
  scripts/
    check-file-length.mjs # 400 目标 / 450 触发 + 共享豁免
    check-boundaries.mjs   # 依赖方向闸门（或 dependency-cruiser）
```

每个 `features/x` 只通过 `index.ts` 暴露公开 API；外部不得 import 其内部文件。`shared` 不 import 任何上层。

---

## 3. 依赖规则（CI 闸门）

| 规则 | 违规示例 |
|---|---|
| `shared` 不能依赖 `features` / `admin` / `routes` / `app` | `shared/ui` import 业务 hook |
| `features/x` 不能 import `features/y` 的内部文件 | `features/vod` 直接拿 `features/pay/state` |
| `admin` 不能 import `web`，`web` 不能 import `admin` | 后台复用 C 端路由 |
| `routes` 只能装配，不写业务逻辑 | 在 route 文件里 `fetch` |
| 页面禁止裸 `fetch` | 组件里直接 `fetch('/api/...')` |

工具：`dependency-cruiser`（与 oxlint 并存）+ `scripts/check-boundaries.mjs`。规则文件进 CI，违反即失败。

---

## 4. 路由与布局

```
app/
  router.tsx
  layouts/WebLayout.tsx
  layouts/AdminLayout.tsx
  guards.ts
```

- TanStack Router 类型化路由；禁止 `path: string`。
- `routes/admin/*` 全部 `lazyRouteComponent`，C 端首屏不加载后台 chunk。
- 两套 Provider 分开：**不共用 QueryClient**、错误边界分开、登录态读取分开。
- `/vod/{id}`、`/play/*`、`/sitemap.xml`、`/robots.txt` 由 Go 命中，SPA 不注册，只生成链接。
- 搜索参数用 zod schema 解析；URL 是唯一状态源。

---

## 5. 数据层

```
shared/api/
  client.ts        # fetch、form-urlencoded、{code,msg,data} 解包、401 跳登录
  errors.ts        # code → 用户文案
  queryKeys.ts     # 全局 key 工厂，页面禁止手写数组
```

- 页面与 feature 只能调 `shared/api` 或自己的 `api.ts`。
- Query key 由 feature 定义并导出（`vodKeys.detail(id)`），失效按前缀。
- 登录 / 登出必须 `queryClient.clear()`；不同账号不共享缓存。
- GET 可重试、POST 不自动重试；所有请求带 `AbortSignal`。
- DTO 类型按 Go 契约一份；每个新接口配真实响应 fixture，CI 做结构比对。
- 表单与路由参数用 zod；不要求每个响应都过 zod。

---

## 6. 状态分层

| 状态 | 归属 |
|---|---|
| 服务端数据 | TanStack Query |
| URL 状态 | Router（搜索词、筛选、分页） |
| 页面临时状态 | `useState` / `useReducer` |
| 跨页客户端状态 | 仅播放器、弹幕设置、后台预览平台，小 store（Context/Zustand） |

不引 Redux。

---

## 7. 视觉

- `tokens.css` 从 Kotlin 设计令牌生成，Tailwind 只映射 CSS 变量；页面禁止十六进制与裸 px。
- `shared/ui` 只放无业务原子组件；Hero/Rail/Card/Player 属于 feature。
- dev 路由 `/__ui` 展示全部组件与状态，作为视觉验收页。

---

## 8. 性能预算

| 指标 | 门槛 |
|---|---|
| 首屏 JS（不含播放器） | ≤ 200 KB gzip |
| 路由分包 | 每个 feature 一个 chunk |
| LCP | ≤ 2.5s（4G 中端机） |
| 海报 | WebP/AVIF、多档宽、固定宽高比 |
| 缓存 | hash 资源 `immutable`，`index.html` `no-store` |

CI 用 `size-limit` 卡首屏，超预算直接失败。

---

## 9. 错误与观测

- 每个 layout 一个错误边界；路由级错误不白屏。
- Sentry（或 GlitchTip）带 release + source map；`web-vitals` 上报 LCP/INP/CLS。
- 接口错误按 `code` 分类；`9001`（契约漂移）单独告警。

---

## 10. 测试矩阵

| 层 | 工具 | 覆盖 |
|---|---|---|
| 纯函数/令牌 | Vitest | 解析、格式化、权限判断 |
| 组件/hooks | Testing Library | 表单校验、空态、错误态 |
| 契约 | MSW + fixture | 每个接口的解析与错误壳 |
| E2E | Playwright | 首页→搜索→详情→播放→登录→下单→登出 |
| 视觉 | Playwright 截图 | 375/768/1440 三档关键页 |
| 无障碍 | axe | 关键流程零 critical |

E2E 跑在 seeded 后端（MySQL + 迁移 + fixture），不 mock 网络。

---

## 11. 构建与发布

- 一次 `npm run build` 出一个 `dist`；`ADMIN_BASE` 构建期注入。
- CI：typecheck → oxlint → dependency-cruiser → 单测 → 契约 → build → size → E2E。
- 产物带 git sha；nginx 静态托管；回滚切 symlink/镜像，不重新构建。
- 生产机不跑构建。

---

## 12. 安全

- 后台路径不是安全边界；安全在 Go：Origin 校验、登录限流、2FA（待补）、CSRF 不进可读 cookie（待补）。
- CSP：`default-src 'self'`，禁止 `unsafe-eval`。
- 评论/弹幕按文本渲染；所有外链 `rel="noopener noreferrer"`。
- 依赖审计进 CI（`npm audit --prod` 或 osv-scanner）。

---

## 13. 文件规模：先判断，再拆或豁免

400 行是目标，450 是**触发判断**，不是"必须拆"的硬指令。为了行数硬拆出 `Part2.kt` / `helpers2.ts`，会把一个内聚单元切成两个需要同步修改的文件，比超限更难维护。

### 13.1 判断顺序

1. 这个文件是否有**多个变更理由**？有 → 拆。
2. 是否混了多层（UI + 网络 + 业务规则）？是 → 拆。
3. 是否是**注册表 / 路由表 / 状态机 / 生成代码**？是 → 倾向不拆，拆开反而破坏顺序与总览。
4. 拆开后是否必须同时改两处才能保持一个不变量？是 → 不拆。
5. 只是"多了一段注释/常量/import"？先压缩，不拆。

拆的时候按**职责**切，不按行数切；禁止 `Part2`、`Utils2`、`Misc`。

### 13.2 不拆必须登记豁免

登记文件：`config/file-size-exemptions.json`（仓库根，Android / Go / 前端共用）。

```json
{
  "exemptions": [
    {
      "path": "starveil-server/frontend/admin/src/components/charts/GlobeRegions.tsx",
      "maxLines": 500,
      "reason": "cobe 地球：几何投影 + 拖拽 + 锚点标签 + 主题监听同属一个渲染单元，拆开要在两个文件间来回跳",
      "owner": "admin",
      "reviewBy": "2027-03-31"
    }
  ]
}
```

字段：`path`（仓库相对路径）、`maxLines`（当前行数 + 不超过 10% 余量）、`reason`（为什么拆了更差）、`owner`、`reviewBy`（≤ 6 个月）。

已落地读取同一份登记的闸门：

| 模块 | 闸门 |
|---|---|
| Android | `verifyFileLength`（根 `build.gradle.kts`） |
| Go | `starveil-server/tools/gate` 的 `filesize` |
| Admin | `starveil-server/frontend/admin/scripts/check-file-length.mjs` |
| C 端 | `starveil-server/frontend/scripts/check-file-length.mjs` |

### 13.3 闸门行为

- 文件 > 450 且无豁免 → 失败，提示"拆分或登记豁免"。
- 文件 > 豁免的 `maxLines` → 失败（豁免不是无限额度，涨了要重新评估）。
- 文件 ≤ 450 但仍有豁免 → 失败（失效豁免必须删除）。
- `reviewBy` 过期 → 失败（重新判断，不允许永久豁免）。
- 测试源码不计入（夹具与内联 JSON 天然长）；`@Suppress`、注释忽略、改扩展名都不算豁免。

### 13.4 适用面

`.kt` 主源码、`.go`、`.ts/.tsx` 共用同一套阈值与豁免文件。detekt 的 `LargeClass` / `LongMethod` / 复杂度阈值仍是硬门槛，不受本机制影响。

---

## 14. Definition of Done

新增一个 feature 只需要：

1. `features/<name>/` 一个目录，公开 `index.ts`；
2. `routes/web/` 挂一行；
3. 依赖闸门、文件规模、契约、包体预算全部自动通过。

做不到这三条，目录分得再漂亮也只是文件夹。

---

## 15. 与旧文档的差异

- 不再使用 `pnpm-workspace`、`web/` + `admin/` 两个包；统一为 `frontend/` 一个 package。
- 后台源码在 `frontend/admin/`，与 C 端共享 `package.json` / `node_modules` / 锁文件；
  构建是两个 Vite 入口（`dist/` 与 `dist/admin/`），不是一个 bundle。
- `ADMIN_BASE` 只影响后台产物的资源前缀与部署路径，不再是安全边界。
- SEO 公开页由 Go 渲染，SPA 不注册 `/vod/*` 与 `/play/*`。
