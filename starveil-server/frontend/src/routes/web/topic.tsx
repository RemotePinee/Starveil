import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const topicRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/topic/$topicId',
  component: lazyRouteComponent(() => import('@/features/topic/TopicDetailPage'), 'TopicDetailPage'),
});
