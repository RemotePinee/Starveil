import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

/**
 * `/play/:id?sid=&ep=` 是 `/watch/$vodId/$sid/$nid` 的对外别名。
 *
 * 助手卡片右下角的播放按钮直接进这里，不经详情页。
 * sid/ep 走 search 参数，WatchPage 内部统一归一化。
 */
export const playAliasRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/play/$id',
  component: lazyRouteComponent(() => import('@/features/watch/WatchPage'), 'WatchPage'),
});
