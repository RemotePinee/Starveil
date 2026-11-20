import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const withdrawRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/withdraw',
  component: lazyRouteComponent(() => import('@/features/withdraw/WithdrawPage'), 'WithdrawPage'),
});
