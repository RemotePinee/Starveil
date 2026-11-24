import { createRootRoute, createRoute, createRouter, lazyRouteComponent } from '@tanstack/react-router';
import { Shell } from '@/components/shell/Shell';
import { AdminError } from '@/components/shell/AdminError';

const rootRoute = createRootRoute({ component: Shell, errorComponent: AdminError });

/**
 * 路由全部逐个声明（不用 map 批量生成）：@tanstack/react-router 靠字面量
 * 推导 `to` 的联合类型，批量 map 会把路径退化成 `string`，
 * 顶栏的 <Link to="/collect"> 立刻报类型错。
 *
 * 页面全部走 lazyRouteComponent：后台首包只含外壳与路由表，登录/概览/设置等
 * 各自成 chunk。props 固定的页面（推荐位、通用资源页）用薄包装模块保持具名导出。
 */

// 独立登录页：不套后台外壳（Shell 里对 /login 直接渲染 Outlet）
const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  component: lazyRouteComponent(() => import('@/features/auth/LoginPage'), 'LoginPage'),
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: lazyRouteComponent(() => import('@/features/dashboard/DashboardPage'), 'DashboardPage'),
});

// 首页装修：编排 + 轮播 / 快捷入口 / 首页栏目 / 三个推荐位
const homeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home',
  component: lazyRouteComponent(() => import('@/features/home/ComposePage'), 'ComposePage'),
});
const bannersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/banners',
  component: lazyRouteComponent(() => import('@/features/home/BannersPage'), 'BannersPage'),
});
const linksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/links',
  component: lazyRouteComponent(() => import('@/features/home/LinksPage'), 'LinksPage'),
});
const blocksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/blocks',
  component: lazyRouteComponent(() => import('@/features/home/BlocksPage'), 'BlocksPage'),
});
const featuredRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/featured',
  component: lazyRouteComponent(() => import('@/features/home/FeaturedRoutes'), 'FeaturedRoute'),
});
const hotRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/hot',
  component: lazyRouteComponent(() => import('@/features/home/FeaturedRoutes'), 'HotRoute'),
});
const guessRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/guess',
  component: lazyRouteComponent(() => import('@/features/home/FeaturedRoutes'), 'GuessRoute'),
});

// 手写功能页：字段比通用资源页多，各自独立成页
const pushRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/push',
  component: lazyRouteComponent(() => import('@/features/push/PushPage'), 'PushPage'),
});
// 新片预告：展示模式 + 每部片的透明主视觉（Web 专用板块）
const trailerRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/trailer',
  component: lazyRouteComponent(() => import('@/features/trailer/TrailerPage'), 'TrailerPage'),
});
const releaseRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/release',
  component: lazyRouteComponent(() => import('@/features/release/ReleasePage'), 'ReleasePage'),
});
const payRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/pay',
  component: lazyRouteComponent(() => import('@/features/pay/PayPage'), 'PayPage'),
});
const withdrawRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/withdraw',
  component: lazyRouteComponent(() => import('@/features/withdraw/WithdrawPage'), 'WithdrawPage'),
});
// 交易闭环的两端：退款要人工确认，对账只摆差异（处置另有入口）
const refundsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/refunds',
  component: lazyRouteComponent(() => import('@/features/refunds/RefundPage'), 'RefundPage'),
});
const reconcileRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/reconcile',
  component: lazyRouteComponent(() => import('@/features/reconcile/ReconcilePage'), 'ReconcilePage'),
});
const collectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/collect',
  component: lazyRouteComponent(() => import('@/features/collect/CollectPage'), 'CollectPage'),
});
const collectLogRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/collect/logs',
  component: lazyRouteComponent(() => import('@/features/collect/CollectLogPage'), 'CollectLogPage'),
});

// 横版海报补图：按片名从 TMDB 补 backdrop，属于内容运营而不是系统设置
const backdropRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/backdrop',
  component: lazyRouteComponent(() => import('@/features/backdrop/BackdropPage'), 'BackdropPage'),
});
const cardsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/cards',
  component: lazyRouteComponent(() => import('@/features/cards/CardsPage'), 'CardsPage'),
});
const cronRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/cron',
  component: lazyRouteComponent(() => import('@/features/cron/CronPage'), 'CronPage'),
});
const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings',
  component: lazyRouteComponent(() => import('@/features/settings/SettingsPage'), 'SettingsPage'),
});
const adminUsersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/adminusers',
  component: lazyRouteComponent(() => import('@/features/adminusers/AdminUsersPage'), 'AdminUsersPage'),
});

// 资源页：一份 schema 覆盖片库/专题/直播/订单/用户等，全部走真接口
const contentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/content',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'ContentRoute'),
});
const topicsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/topics',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'TopicsRoute'),
});
const liveRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/live',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'LiveRoute'),
});
const ordersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/orders',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'OrdersRoute'),
});
const usersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/users',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'UsersRoute'),
});
const categoriesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/categories',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'CategoriesRoute'),
});
const groupsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/groups',
  component: lazyRouteComponent(() => import('@/features/groups/GroupsPage'), 'GroupsPage'),
});
const playersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/players',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'PlayersRoute'),
});
const plansRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/plans',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'PlansRoute'),
});
const danmakuRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/danmaku',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'DanmakuRoute'),
});
const commentsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/comments',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'CommentsRoute'),
});
const gbookRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/gbook',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'GbookRoute'),
});
const liveGroupsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/livegroups',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'LiveGroupsRoute'),
});
const sourcesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/sources',
  component: lazyRouteComponent(() => import('@/features/resources/ResourceRoutes'), 'SourcesRoute'),
});

const routeTree = rootRoute.addChildren([
  loginRoute,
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
  playersRoute,
  danmakuRoute,
  commentsRoute,
  gbookRoute,
  liveGroupsRoute,
  sourcesRoute,
]);

export const router = createRouter({
  routeTree,
  // 与 vite.config.ts 的 base:'/admin/' 是同一件事的两端：
  // vite 让产物资源路径带 /admin/ 前缀，router 负责按 /admin 剥掉前缀再匹配路由表。
  // 只改一边的表现是：外壳与顶栏正常渲染，内容区却是 Not Found——因为路由表里
  // 根本没有 /admin 这条路径，浏览器地址永远不会命中 '/'。
  basepath: '/admin',
  defaultPreload: 'intent',
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
