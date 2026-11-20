import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const pointsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/points',
  component: lazyRouteComponent(() => import('@/features/points/PointsPage'), 'PointsPage'),
});
