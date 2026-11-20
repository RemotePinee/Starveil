import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const watchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/watch/$vodId/$sid/$nid',
  component: lazyRouteComponent(() => import('@/features/watch/WatchPage'), 'WatchPage'),
});
