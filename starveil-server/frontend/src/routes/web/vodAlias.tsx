import { createRoute, lazyRouteComponent, notFound } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

/**
 * `/vod/:id` 是 `/detail/$vodId` 的对外别名。
 *
 * 目的：助手卡片、外链、埋点统一用短路径，但不改现有 canonical（旧路由保留，
 * 避免 SEO 重复收录与旧链接断裂）。组件内部用 `strict: false` 读参数，
 * 两个路由共用同一个 DetailPage。
 *
 * `beforeLoad` 先做数字校验：`/vod/abc`、`/vod/-1` 直接 404，
 * 不让非法参数进页面再发一轮无意义的接口请求（安全检查 P1 第 7 条）。
 */
export const vodAliasRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/vod/$id',
  beforeLoad: ({ params }) => {
    const id = Number(params.id);
    if (!Number.isInteger(id) || id <= 0) throw notFound();
  },
  component: lazyRouteComponent(() => import('@/features/detail/DetailPage'), 'DetailPage'),
});
