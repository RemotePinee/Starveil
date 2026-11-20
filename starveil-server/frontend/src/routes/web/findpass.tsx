import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const findpassRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/findpass',
  component: lazyRouteComponent(() => import('@/features/auth/FindPassPage'), 'FindPassPage'),
});
