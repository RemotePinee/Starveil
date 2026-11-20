import { createRootRoute, createRoute, createRouter } from '@tanstack/react-router';
import { Shell } from '@/components/shell/Shell';
import { DashboardPage } from '@/features/dashboard/DashboardPage';
import { ComposePage } from '@/features/home/ComposePage';
import { BannersPage } from '@/features/home/BannersPage';
import { LinksPage } from '@/features/home/LinksPage';
import { BlocksPage } from '@/features/home/BlocksPage';
import { FeaturedPage } from '@/features/home/FeaturedPage';
import { PushPage } from '@/features/push/PushPage';
import { ReleasePage } from '@/features/release/ReleasePage';
import { PayPage } from '@/features/pay/PayPage';
import { WithdrawPage } from '@/features/withdraw/WithdrawPage';
import { RefundPage } from '@/features/refunds/RefundPage';
import { ReconcilePage } from '@/features/reconcile/ReconcilePage';
import { SettingsPage } from '@/features/settings/SettingsPage';
import { ResourcePage } from '@/features/resources/ResourcePage';
import { GroupsPage } from '@/features/groups/GroupsPage';
import { CollectPage } from '@/features/collect/CollectPage';
import { CollectLogPage } from '@/features/collect/CollectLogPage';
import { CardsPage } from '@/features/cards/CardsPage';
import { CronPage } from '@/features/cron/CronPage';
import { LoginPage } from '@/features/auth/LoginPage';
import { AdminUsersPage } from '@/features/adminusers/AdminUsersPage';
import { RESOURCES } from '@/features/resources/schema';

const rootRoute = createRootRoute({ component: Shell });

/**
 * 路由全部逐个声明（不用 map 批量生成）：@tanstack/react-router 靠字面量
 * 推导 `to` 的联合类型，批量 map 会把路径退化成 `string`，
 * 顶栏的 <Link to="/collect"> 立刻报类型错。
 */

// 独立登录页：不套后台外壳（Shell 里对 /login 直接渲染 Outlet）
const loginRoute = createRoute({ getParentRoute: () => rootRoute, path: '/login', component: LoginPage });

const indexRoute = createRoute({ getParentRoute: () => rootRoute, path: '/', component: DashboardPage });

// 首页装修：编排 + 轮播 / 快捷入口 / 专区 / 三个推荐位，与插件 HomePage 一一对应
const homeRoute = createRoute({ getParentRoute: () => rootRoute, path: '/home', component: ComposePage });
const bannersRoute = createRoute({ getParentRoute: () => rootRoute, path: '/home/banners', component: BannersPage });
const linksRoute = createRoute({ getParentRoute: () => rootRoute, path: '/home/links', component: LinksPage });
const blocksRoute = createRoute({ getParentRoute: () => rootRoute, path: '/home/blocks', component: BlocksPage });
const featuredRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/featured',
  component: () => <FeaturedPage position="featured" />,
});
const hotRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/hot',
  component: () => <FeaturedPage position="hot" />,
});
const guessRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home/guess',
  component: () => <FeaturedPage position="guess" />,
});

// 手写功能页：字段比通用资源页多，各自独立成页
const pushRoute = createRoute({ getParentRoute: () => rootRoute, path: '/push', component: PushPage });
const releaseRoute = createRoute({ getParentRoute: () => rootRoute, path: '/release', component: ReleasePage });
const payRoute = createRoute({ getParentRoute: () => rootRoute, path: '/pay', component: PayPage });
const withdrawRoute = createRoute({ getParentRoute: () => rootRoute, path: '/withdraw', component: WithdrawPage });
// 交易闭环的两端：退款要人工确认，对账只摆差异（处置另有入口）
const refundsRoute = createRoute({ getParentRoute: () => rootRoute, path: '/refunds', component: RefundPage });
const reconcileRoute = createRoute({ getParentRoute: () => rootRoute, path: '/reconcile', component: ReconcilePage });
const collectRoute = createRoute({ getParentRoute: () => rootRoute, path: '/collect', component: CollectPage });
const collectLogRoute = createRoute({ getParentRoute: () => rootRoute, path: '/collect/logs', component: CollectLogPage });
const cardsRoute = createRoute({ getParentRoute: () => rootRoute, path: '/cards', component: CardsPage });
const cronRoute = createRoute({ getParentRoute: () => rootRoute, path: '/cron', component: CronPage });
const settingsRoute = createRoute({ getParentRoute: () => rootRoute, path: '/settings', component: SettingsPage });
const adminUsersRoute = createRoute({ getParentRoute: () => rootRoute, path: '/adminusers', component: AdminUsersPage });

// 资源页：一份 schema 覆盖片库/专题/直播/订单/用户等，全部走真接口
const contentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/content',
  component: () => <ResourcePage name={'content' as keyof typeof RESOURCES} />,
});
const topicsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/topics',
  component: () => <ResourcePage name={'topics' as keyof typeof RESOURCES} />,
});
const liveRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/live',
  component: () => <ResourcePage name={'live' as keyof typeof RESOURCES} />,
});
const ordersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/orders',
  component: () => <ResourcePage name={'orders' as keyof typeof RESOURCES} />,
});
const usersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/users',
  component: () => <ResourcePage name={'users' as keyof typeof RESOURCES} />,
});
const categoriesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/categories',
  component: () => <ResourcePage name={'categories' as keyof typeof RESOURCES} />,
});
const groupsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/groups',
  component: GroupsPage,
});
const playersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/players',
  component: () => <ResourcePage name={'players' as keyof typeof RESOURCES} />,
});
const plansRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/plans',
  component: () => <ResourcePage name={'plans' as keyof typeof RESOURCES} />,
});
const danmakuRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/danmaku',
  component: () => <ResourcePage name={'danmaku' as keyof typeof RESOURCES} />,
});
const commentsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/comments',
  component: () => <ResourcePage name={'comments' as keyof typeof RESOURCES} />,
});
const gbookRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/gbook',
  component: () => <ResourcePage name={'gbook' as keyof typeof RESOURCES} />,
});
const liveGroupsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/livegroups',
  component: () => <ResourcePage name={'livegroups' as keyof typeof RESOURCES} />,
});
const sourcesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/sources',
  component: () => <ResourcePage name={'sources' as keyof typeof RESOURCES} />,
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
  payRoute,
  withdrawRoute,
  refundsRoute,
  reconcileRoute,
  collectRoute,
  collectLogRoute,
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
