# Starveil Web / 后台前端架构

> 状态：已落地。范围：`starveil-server/frontend`，一个 package 承载 C 端与运营后台两个 Vite 入口。

---

## 1. 原则

一个 package、一份依赖树、一次 `npm ci`，但两个入口分开构建：

- C 端：`frontend/src/`，产物 `dist/`，根路径。
- 后台：`frontend/admin/src/`，产物 `dist/admin/`，由 nginx 挂在 `/admin/`。
- 两端共享 `package.json` / `package-lock.json` / `node_modules` / Tailwind 依赖；
  **不共享**路由、组件、设计令牌与业务代码——后台是独立运营台，不跟 C 端首屏预算。

不做：微前端、第二个 UI 框架、第二个请求库、GraphQL。

## 2. 目录（当前实际结构）

```
frontend/
  package.json            # 两个入口共用的脚本与依赖
  vite.config.ts          # C 端入口
  index.html
  src/
    main.tsx
    app/                  # App.tsx、router.tsx、queryClient.ts
    routes/web/           # C 端路由声明（薄）
    features/             # about account auth assistant catalog home legal live
                          # membership messages orders points rank search
                          # shortplay topic watch withdraw
    shared/
      ads/                # 开屏/信息流/横幅/暂停/激励视频组件与判定
      api/                # fetch 封装、auth、ads、queryKeys、telemetry
      ui/                 # 无业务原子组件
      layout/             # SiteHeader / SiteFooter / WebLayout
      lib/                # 纯函数与 cn()（extendTailwindMerge 注册自定义令牌）
      styles/             # tokens.css、global.css、Tailwind 入口
      theme/              # ThemeProvider
  admin/
    index.html
    vite.config.ts        # 后台入口，base=/admin/（ADMIN_BASE 可配）
    src/
      main.tsx
      router.tsx          # 路由表 + lazy 页面
      components/         # shell / ui / charts
      features/           # 概览、首页装修、内容、交易、用户、系统、采集、运营助手
      lib/                # api、错误、主题、hooks
      styles/             # 后台自己的 tokens/theme/components
  scripts/
    check-file-length.mjs
    check-tokens.mjs
    check-boundaries.mjs
    gen-kb-settings.mjs
  e2e/                    # Playwright（跑构建产物）
```

后台不 import `src/`（C 端）的任何文件；C 端也不 import `admin/`。

## 3. 依赖方向与闸门

C 端由 `scripts/check-boundaries.mjs` 做静态检查，方向是：

```
app → routes → features → shared
```

- `shared` 不能依赖 `features` / `routes` / `app`。
- `features/a` 不能直接 import `features/b` 的内部文件；跨 feature 复用先下沉到 `shared`。
- `routes` 只装配页面，不写 `fetch` 与业务逻辑。
- 页面禁止裸 `fetch`，统一走 `shared/api/client.ts`。

**当前限制**：该脚本只扫描 `src/`，后台 `admin/src/` 的依赖方向靠评审与构建约束
（后台入口独立，`@/` 别名指向 `admin/src`）；新增后台跨模块 import 时按同一方向人工检查。

## 4. 路由与布局

- C 端：TanStack Router，路由表在 `src/app/router.tsx`，页面声明在 `src/routes/web/*`。
- 后台：TanStack Router，路由表在 `admin/src/router.tsx`，页面组件在 `admin/src/features/*`；
  页面全部 `lazyRouteComponent`，首包只含外壳与路由表，根路由有 `AdminError` 错误边界。
- C 端布局：`src/shared/layout/WebLayout.tsx`（页头/页脚/主题）。
- 后台布局：`admin/src/components/shell/Shell.tsx`。
- `/vod/{id}`、`/play/{vod}/{sid}/{nid}`、`/sitemap.xml`、`/robots.txt` 由 Go 提供 SEO / 匿名分享直出；SPA 同时注册了 `/vod/$id`、`/play/$id` 短链别名路由（供 AI 推荐卡与站内跳转）及 `/assistant` 独立页。
- C 端搜索参数由 `features/*/searchParams.ts` 解析；不引 zod。

## 5. 数据层

```
shared/api/client.ts   # fetch、form-urlencoded、{code,msg,data} 解包、401 跳登录
shared/api/auth.ts     # 当前用户/登录态
shared/api/ads.ts      # 激励视频 session → progress → complete
shared/api/queryKeys.ts# 全局 key 工厂
shared/api/telemetry.ts# 错误与 Web Vitals，未配置 VITE_TELEMETRY_URL 时静默
```

- 页面与 feature 只调 `shared/api` 或自己的 `api.ts`。
- 服务端数据用 TanStack Query；key 由 feature 定义，失效按前缀。
- 登录 / 登出必须清 Query 缓存；不同账号不共享缓存。
- POST 用表单编码（与 Android/Go 契约一致），`messageRead` 也接受 JSON。
- 后端无 CORS：Web 必须与 `/api/`、`/admin/api/` 同源部署。

## 6. 状态

| 状态 | 归属 |
|---|---|
| 服务端数据 | TanStack Query |
| URL 状态 | Router 搜索参数 |
| 页面临时状态 | `useState` / `useReducer` |
| 跨页客户端状态 | 仅播放器、弹幕设置等小范围 Context |

不引 Redux / Zustand。

## 7. 视觉

- C 端令牌：`src/shared/styles/tokens.css` + Tailwind 映射；页面禁止十六进制与裸 px。C 端强调色固定黑白极简（不跟随后台 `app_theme_ui` 皮肤），全局圆角遵循 Material 3 阶梯（卡片/海报 `16px`、面板 `24px`、控件 `12px`、按钮与胶囊 `999px`），`cn()` 通过 `extendTailwindMerge` 注册自定义字号与圆角组避免 `text-on-accent` 被字号类误覆盖。
- 后台令牌：`admin/src/styles/tokens.css`，独立于 C 端，避免两套设计互相覆盖。
- `shared/ui` 只放无业务原子组件；Hero/Rail/Card/Player 属于 feature。
- 没有 `/__ui` 视觉验收路由；组件验收走页面与 Playwright 截图。

## 8. 构建与部署

- `npm run build` 依次跑 `build:web`、`build:admin`，产出 `dist/` 与 `dist/admin/`。
- 后台资源前缀由构建期 `ADMIN_BASE` 注入（默认 `/admin/`），与 Go 的接口前缀、
  cookie Path、nginx location 同源。
- `WITH_ADMIN=0` 在上传后删除 `dist/admin`，不影响 C 端产物。
- 生产机不跑构建；CI 在 `starveil-server/**` 变更时跑 `npm run gate`、构建与 Playwright E2E。

## 9. 测试

| 层 | 工具 | 覆盖 |
|---|---|---|
| 纯函数 | Vitest | 解析、格式化、筛选参数、资源映射 |
| E2E | Playwright | 5 条：首页、搜索、付费墙、弹幕、评论（跑在 dist 上） |

Go 侧的接口契约测试在 `starveil-server/internal/transport/dto`，前端不重复 mock 后端。

## 10. 文件规模：先判断，再拆或豁免

400 行是目标，450 是**触发判断**，不是"必须拆"的硬指令。判断顺序：

1. 是否有多个变更理由？有 → 拆。
2. 是否混了多层（UI + 网络 + 业务规则）？是 → 拆。
3. 是否是注册表 / 路由表 / 状态机 / 生成代码？是 → 倾向不拆。
4. 拆开后是否必须同时改两处才能保持不变量？是 → 不拆。
5. 只是多了注释 / 常量 / import？先压缩。

不拆必须登记根目录 `config/file-size-exemptions.json`，字段与阈值见 `AGENTS.md` 第 2 节。

| 模块 | 闸门 |
|---|---|
| Android | `verifyFileLength`（根 `build.gradle.kts`） |
| iOS | `StarveilGate`（`starveil-ios/Tools/StarveilGate`，由 `./starveil-ios/scripts/gate.sh` 执行） |
| Go | `starveil-server/tools/gate` |
| C 端 / 后台 | `frontend/scripts/check-file-length.mjs`（后台由 `npm run gate:length` 一并跑） |

## 11. Definition of Done

新增一个 C 端 feature：

1. `src/features/<name>/` 放页面、状态与 `api.ts`；
2. `src/routes/web/<name>.tsx` 声明路由，`src/app/router.tsx` 挂一行；
3. `npm run gate` 通过（typecheck、oxlint、令牌、行数、依赖方向、单测）。

新增后台页面：

1. `admin/src/features/<name>/`；
2. `admin/src/router.tsx` 挂路由；
3. `npm run gate` 通过。
