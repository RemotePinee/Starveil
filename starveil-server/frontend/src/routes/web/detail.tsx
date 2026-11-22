import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const detailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/detail/$vodId',
  component: lazyRouteComponent(() => import('@/features/detail/DetailPage'), 'DetailPage'),
});
