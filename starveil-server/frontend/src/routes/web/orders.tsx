import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const ordersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/orders',
  component: lazyRouteComponent(() => import('@/features/orders/OrdersPage'), 'OrdersPage'),
});
