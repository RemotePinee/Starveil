import { createRootRoute, createRoute, createRouter } from '@tanstack/react-router';
import { Shell } from '@/components/shell/Shell';
import { DashboardPage } from '@/features/dashboard/DashboardPage';
import { ComposePage } from '@/features/home/ComposePage';
import { SettingsPage } from '@/features/settings/SettingsPage';
import { PlaceholderPage } from '@/features/PlaceholderPage';
import { ResourcePage } from '@/features/resources/ResourcePage';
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
].map(({ path, name }) =>
  createRoute({
    getParentRoute: () => rootRoute,
    path,
    component: () => <ResourcePage name={name as keyof typeof RESOURCES} />,
  }),
);

// 站点设置：schema 驱动，键集合由后端校验
const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings',
  component: SettingsPage,
});

type PageDef = { path: string; title: string; description: string; planned: string[] };

/** 待实现页面：路径与顶栏 NAV 一一对应。 */
const PAGES: PageDef[] = [
  {
    path: '/collect',
    title: '采集',
    description: '资源站绑定、采集任务与失败重试',
    planned: ['资源站列表与绑定状态', '手动触发采集与进度', '失败条目重试与换源', '采集日志与 P95 耗时'],
  },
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

const routeTree = rootRoute.addChildren([indexRoute, homeRoute, settingsRoute, ...resourceRoutes, ...pageRoutes]);

export const router = createRouter({ routeTree, defaultPreload: 'intent' });

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
