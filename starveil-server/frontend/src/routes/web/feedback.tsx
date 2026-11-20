import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const feedbackRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/feedback',
  component: lazyRouteComponent(() => import('@/features/messages/FeedbackPage'), 'FeedbackPage'),
});
