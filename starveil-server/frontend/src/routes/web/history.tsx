import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const historyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/history',
  component: lazyRouteComponent(() => import('@/features/account/HistoryPage'), 'HistoryPage'),
});
