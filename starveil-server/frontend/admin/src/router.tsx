import { createRootRoute, createRoute, createRouter, lazyRouteComponent, redirect } from '@tanstack/react-router';
import { Shell } from '@/components/shell/Shell';
import { AdminError } from '@/components/shell/AdminError';
import { RoutePending } from '@/components/shell/RoutePending';

const rootRoute = createRootRoute({ errorComponent: AdminError });

/**
 * 后台外壳是"无路径布局路由"，登录页与它是兄弟。
 *
 * 之前外壳直接挂在 root 上，再由 Shell 自己判断 `pathname === '/login'` 决定渲染不渲染。
 * 那个判断读的是 location，而 `<Outlet />` 渲染的是当前 match，导航瞬间两者差一帧：
 *   - 登录成功：pathname 先变成 '/'，登录页还留在 Outlet 里 → 顶栏先出现、把登录页顶下去；
 *   - 退出登录：pathname 先变成 '/login'，后台页面还留在 Outlet 里 → 外壳内边距没了，整页往上跳。
 * 做成布局路由后，外壳只在它的 match 命中时渲染，两个方向都不会再有中间帧。
 */
const shellRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: '_shell',
  component: Shell,
});

/**
 * 路由全部逐个声明（不用 map 批量生成）：@tanstack/react-router 靠字面量
 * 推导 `to` 的联合类型，批量 map 会把路径退化成 `string`，
 * 顶栏的 <Link to="/collect"> 立刻报类型错。
 *
 * 页面全部走 lazyRouteComponent：后台首包只含外壳与路由表，登录/概览/设置等
 * 各自成 chunk。props 固定的页面（推荐位、通用资源页）用薄包装模块保持具名导出。
 */

// 独立登录页：与外壳同级，不套后台布局
const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  component: lazyRouteComponent(() => import('@/features/auth/LoginPage'), 'LoginPage'),
});

const indexRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/',
  component: lazyRouteComponent(() => import('@/features/dashboard/DashboardPage'), 'DashboardPage'),
});

// 首页装修：编排 + 轮播 / 快捷入口 / 首页栏目 / 三个推荐位
const homeRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/home',
  component: lazyRouteComponent(() => import('@/features/home/ComposePage'), 'ComposePage'),
});
const bannersRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/home/banners',
  component: lazyRouteComponent(() => import('@/features/home/BannersPage'), 'BannersPage'),
});
const linksRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/home/links',
  component: lazyRouteComponent(() => import('@/features/home/LinksPage'), 'LinksPage'),
});
const blocksRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/home/blocks',
  component: lazyRouteComponent(() => import('@/features/home/BlocksPage'), 'BlocksPage'),
});
const featuredRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/home/featured',
  component: lazyRouteComponent(() => import('@/features/home/FeaturedRoutes'), 'FeaturedRoute'),
});
const hotRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/home/hot',
  component: lazyRouteComponent(() => import('@/features/home/FeaturedRoutes'), 'HotRoute'),
});
const guessRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/home/guess',
  component: lazyRouteComponent(() => import('@/features/home/FeaturedRoutes'), 'GuessRoute'),
});

// 手写功能页：字段比通用资源页多，各自独立成页
const pushRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/push',
  component: lazyRouteComponent(() => import('@/features/push/PushPage'), 'PushPage'),
});
// 新片预告：展示模式 + 每部片的透明主视觉（Web 专用板块）
const trailerRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/trailer',
  component: lazyRouteComponent(() => import('@/features/trailer/TrailerPage'), 'TrailerPage'),
});
const releaseRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/release',
  component: lazyRouteComponent(() => import('@/features/release/ReleasePage'), 'ReleasePage'),
});
const payRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/pay',
  component: lazyRouteComponent(() => import('@/features/pay/PayPage'), 'PayPage'),
});
const withdrawRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/withdraw',
  component: lazyRouteComponent(() => import('@/features/withdraw/WithdrawPage'), 'WithdrawPage'),
});
// 交易闭环的两端：退款要人工确认，对账只摆差异（处置另有入口）
const refundsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/refunds',
  component: lazyRouteComponent(() => import('@/features/refunds/RefundPage'), 'RefundPage'),
});
const reconcileRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/reconcile',
  component: lazyRouteComponent(() => import('@/features/reconcile/ReconcilePage'), 'ReconcilePage'),
});
const collectRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/collect',
  component: lazyRouteComponent(() => import('@/features/collect/CollectPage'), 'CollectPage'),
});
const collectLogRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/collect/logs',
  component: lazyRouteComponent(() => import('@/features/collect/CollectLogPage'), 'CollectLogPage'),
});
const collectMergeRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/collect/merge',
  component: lazyRouteComponent(() => import('@/features/collect/MergeReviewPage'), 'MergeReviewPage'),
});

// 横版海报补图：按片名从 TMDB 补 backdrop，属于内容运营而不是系统设置
const backdropRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/backdrop',
  component: lazyRouteComponent(() => import('@/features/backdrop/BackdropPage'), 'BackdropPage'),
});
const cardsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/cards',
  component: lazyRouteComponent(() => import('@/features/cards/CardsPage'), 'CardsPage'),
});
const cronRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/cron',
  component: lazyRouteComponent(() => import('@/features/cron/CronPage'), 'CronPage'),
});
const settingsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/settings',
  component: lazyRouteComponent(() => import('@/features/settings/SettingsPage'), 'SettingsPage'),
});
const adminUsersRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/adminusers',
  component: lazyRouteComponent(() => import('@/features/adminusers/AdminUsersPage'), 'AdminUsersPage'),
});

// 资源页：一份 schema 覆盖片库/专题/直播/订单/用户等，全部走真接口
const contentRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/content',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'ContentRoute'),
});
const topicsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/topics',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'TopicsRoute'),
});
const liveRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/live',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'LiveRoute'),
});
const ordersRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/orders',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'OrdersRoute'),
});
const usersRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/users',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'UsersRoute'),
});
const categoriesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/categories',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'CategoriesRoute'),
});
const groupsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/groups',
  component: lazyRouteComponent(() => import('@/features/groups/GroupsPage'), 'GroupsPage'),
});
const playersRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/players',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'PlayersRoute'),
});
const plansRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/plans',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'PlansRoute'),
});
const tasksRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/tasks',
  component: lazyRouteComponent(() => import('@/features/tasks/TasksPage'), 'TasksPage'),
});
const danmakuRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/danmaku',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'DanmakuRoute'),
});
const commentsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/comments',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'CommentsRoute'),
});
const gbookRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/gbook',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'GbookRoute'),
});
const liveGroupsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/livegroups',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'LiveGroupsRoute'),
});
const sourcesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/sources',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'SourcesRoute'),
});
/*
 * /assistant 只做深链兜底：后台助手已改为顶栏按钮 + 浮层，
 * 不再有独立页面。直接访问该路径时重定向回首页，并带上 openAssistant 标记，
 * 由 TopNav 读到后自动打开浮层——不留第二套并行 UI，也不会 404。
 */
const assistantRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/assistant',
  beforeLoad: () => {
    throw redirect({ to: '/', search: { assistant: 1 } });
  },
});

const routeTree = rootRoute.addChildren([
  // 登录页与外壳同级：进出后台时不会有一帧同时挂着"外壳 + 另一侧的页面"
  loginRoute,
  shellRoute.addChildren([
    indexRoute,
    homeRoute,
    bannersRoute,
    linksRoute,
    blocksRoute,
    featuredRoute,
    hotRoute,
    guessRoute,
    pushRoute,
    releaseRoute,
    trailerRoute,
    payRoute,
    withdrawRoute,
    refundsRoute,
    reconcileRoute,
    collectRoute,
    collectLogRoute,
    collectMergeRoute,
    assistantRoute,
    backdropRoute,
    cardsRoute,
    cronRoute,
    settingsRoute,
    adminUsersRoute,
    contentRoute,
    topicsRoute,
    liveRoute,
    ordersRoute,
    usersRoute,
    categoriesRoute,
    groupsRoute,
    plansRoute,
    tasksRoute,
    playersRoute,
    danmakuRoute,
    commentsRoute,
    gbookRoute,
    liveGroupsRoute,
    sourcesRoute,
  ]),
]);

export const router = createRouter({
  routeTree,
  // 与 vite.config.ts 的 base:'/admin/' 是同一件事的两端：
  // vite 让产物资源路径带 /admin/ 前缀，router 负责按 /admin 剥掉前缀再匹配路由表。
  // 只改一边的表现是：外壳与顶栏正常渲染，内容区却是 Not Found——因为路由表里
  // 根本没有 /admin 这条路径，浏览器地址永远不会命中 '/'。
  basepath: '/admin',
  /*
   * 导航即时感的三个开关，缺一不可（TanStack Router 官方 data-loading 指南的推荐组合）：
   *  1. defaultPreload: 'intent'      —— 悬停/触摸即预取该路由的 chunk 与 loader
   *  2. defaultPreloadStaleTime 无限  —— 预取到的 chunk 不会「过期重下」，白费流量
   *  3. defaultPendingMs: 120         —— 超过 120ms 没就位才出骨架；再快就压根不出，
   *                                      避免"骨架闪一下就没"（那种闪比等待更廉价）
   *  defaultPendingMinMs: 300：骨架一旦出现就至少留 300ms，不会闪一下就消失。
   */
  defaultPreload: 'intent',
  defaultPreloadDelay: 40,
  defaultPreloadStaleTime: 999_999,
  defaultPendingMs: 120,
  defaultPendingMinMs: 300,
  // 骨架替掉「旧页面挂在那儿直到加载完」的默认行为，点下去就有反馈
  defaultPendingComponent: RoutePending,
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
