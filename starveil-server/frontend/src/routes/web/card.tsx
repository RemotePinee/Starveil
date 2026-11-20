import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const cardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/card',
  component: lazyRouteComponent(() => import('@/features/membership/CardPage'), 'CardPage'),
});
