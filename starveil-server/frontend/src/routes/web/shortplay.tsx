import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const shortplayRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/shortplay',
  component: lazyRouteComponent(() => import('@/features/shortplay/ShortPlayPage'), 'ShortPlayPage'),
});
