import { createRootRoute, createRoute, createRouter } from '@tanstack/react-router';
import { Shell } from '@/components/shell/Shell';
import { DashboardPage } from '@/features/dashboard/DashboardPage';
import { ComposePage } from '@/features/home/ComposePage';
import { SettingsPage } from '@/features/settings/SettingsPage';
import { PlaceholderPage } from '@/features/PlaceholderPage';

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
  {
    path: '/content',
    title: '影片库',
    description: '列表、筛选、详情与播放源管理',
    planned: ['分页列表（分类 / 状态 / 关键词 / 排序）', '详情抽屉：基础信息、播放源、集数、试看设置', '批量上下架与分类调整', '采集来源与绑定关系展示'],
  },
  {
    path: '/topics',
    title: '专题',
    description: '专题与专题内影片',
    planned: ['专题增删改', '专题内影片排序', '封面上传与展示样式'],
  },
  {
    path: '/live',
    title: '直播',
    description: '直播源与分组',
    planned: ['直播列表与分组管理', '批量设置分组', '播放地址与启用状态'],
  },
  {
    path: '/push',
    title: '推送与消息',
    description: '站内消息、弹窗与推送',
    planned: ['消息列表与已读统计', '按用户 / 全量推送', '弹窗内容与跳转目标'],
  },
  {
    path: '/release',
    title: '版本与灰度',
    description: '版本下发与强制更新',
    planned: ['版本号 / 下载地址 / 更新说明', '强制更新开关与灰度比例', '历史版本回滚'],
  },
  {
    path: '/orders',
    title: '订单',
    description: '只读查看与对账',
    planned: ['订单列表（时间 / 状态 / 支付方式）', '订单详情与支付回调记录', '导出对账'],
  },
  {
    path: '/withdraw',
    title: '提现审核',
    description: '提现申请与打款',
    planned: ['待审 / 已通过 / 已驳回分栏', '收款码预览与实名校验', '审核与打款状态回写'],
  },
  {
    path: '/users',
    title: '用户',
    description: '账号、会员组与积分',
    planned: ['用户列表与搜索', '会员组调整与到期时间', '积分流水查看', '封禁 / 解封'],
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

const routeTree = rootRoute.addChildren([indexRoute, homeRoute, settingsRoute, ...pageRoutes]);

export const router = createRouter({ routeTree, defaultPreload: 'intent' });

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
