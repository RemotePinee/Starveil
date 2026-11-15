import { createRootRoute, createRoute, createRouter } from '@tanstack/react-router';
import { Shell } from '@/components/shell/Shell';
import { DashboardPage } from '@/features/dashboard/DashboardPage';
import { ComposePage } from '@/features/home/ComposePage';
import { SettingsPage } from '@/features/settings/SettingsPage';
import { PlaceholderPage } from '@/features/PlaceholderPage';
import { ResourcePage } from '@/features/resources/ResourcePage';
import { CollectPage } from '@/features/collect/CollectPage';
import { CardsPage } from '@/features/cards/CardsPage';
import { CronPage } from '@/features/cron/CronPage';
import { RESOURCES } from '@/features/resources/schema';

const rootRoute = createRootRoute({ component: Shell });

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: DashboardPage,
});

// 首页编排：已接后台接口，不再是占位页
const homeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/home',
  component: ComposePage,
});


// 资源页：一份 schema 覆盖片库/专题/直播/推送/订单/提现/用户，全部走真接口
const resourceRoutes = [
  { path: '/content', name: 'content' },
  { path: '/topics', name: 'topics' },
  { path: '/live', name: 'live' },
  { path: '/push', name: 'messages' },
  { path: '/release', name: 'versions' },
  { path: '/orders', name: 'orders' },
  { path: '/withdraw', name: 'withdraws' },
  { path: '/users', name: 'users' },
  { path: '/categories', name: 'categories' },
  { path: '/groups', name: 'groups' },
  { path: '/danmaku', name: 'danmaku' },
  { path: '/comments', name: 'comments' },
  { path: '/pay', name: 'paychannels' },
  { path: '/gbook', name: 'gbook' },
  { path: '/livegroups', name: 'livegroups' },
  { path: '/sources', name: 'sources' },
].map(({ path, name }) =>
  createRoute({
    getParentRoute: () => rootRoute,
    path,
    component: () => <ResourcePage name={name as keyof typeof RESOURCES} />,
  }),
);

// 采集页：队列状态 + 入队，接真接口
const collectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/collect',
  component: CollectPage,
});

const cardsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/cards',
  component: CardsPage,
});

const cronRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/cron',
  component: CronPage,
});

// 站点设置：schema 驱动，键集合由后端校验
const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings',
  component: SettingsPage,
});

type PageDef = { path: string; title: string; description: string; planned: string[] };

/** 待实现页面：路径与顶栏 NAV 一一对应。 */
const PAGES: PageDef[] = [
];

const pageRoutes = PAGES.map((page) =>
  createRoute({
    getParentRoute: () => rootRoute,
    path: page.path,
    component: () => (
      <PlaceholderPage title={page.title} description={page.description} planned={page.planned} />
    ),
  }),
);

const routeTree = rootRoute.addChildren([indexRoute, homeRoute, collectRoute, cardsRoute, cronRoute, settingsRoute, ...resourceRoutes, ...pageRoutes]);

export const router = createRouter({ routeTree, defaultPreload: 'intent' });

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
