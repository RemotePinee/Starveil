import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const topicsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/topic',
  component: lazyRouteComponent(() => import('@/features/topic/TopicsPage'), 'TopicsPage'),
});
