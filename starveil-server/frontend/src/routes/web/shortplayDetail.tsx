import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const shortplayDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/shortplay/$vodId',
  component: lazyRouteComponent(() => import('@/features/shortplay/ShortPlayDetailPage'), 'ShortPlayDetailPage'),
});
