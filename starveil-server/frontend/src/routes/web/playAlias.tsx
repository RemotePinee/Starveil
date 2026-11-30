import { createRoute, lazyRouteComponent, notFound } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

/**
 * `/play/:id?sid=&ep=` 是 `/watch/$vodId/$sid/$nid` 的对外别名。
 *
 * 助手卡片右下角的播放按钮直接进这里，不经详情页。
 * sid/ep 走 search 参数，WatchPage 内部统一归一化。
 *
 * `beforeLoad` 校验 id/sid/ep 都是非负整数：非法参数直接 404，
 * 不把脏值带进播放页（安全检查 P1 第 7 条）。
 */
export const playAliasRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/play/$id',
  beforeLoad: ({ params, search }) => {
    const id = Number(params.id);
    if (!Number.isInteger(id) || id <= 0) throw notFound();

    const { sid, ep } = search as { sid?: string; ep?: string };
    for (const raw of [sid, ep]) {
      if (raw === undefined || raw === '') continue;
      const n = Number(raw);
      if (!Number.isInteger(n) || n < 0) throw notFound();
    }
  },
  component: lazyRouteComponent(() => import('@/features/watch/WatchPage'), 'WatchPage'),
});
