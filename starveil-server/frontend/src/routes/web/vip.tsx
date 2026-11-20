import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const vipRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/vip',
  component: lazyRouteComponent(() => import('@/features/membership/MembershipPage'), 'MembershipPage'),
});
