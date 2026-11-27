import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const catalogRoute = createRoute({
  id: '_catalog',
  getParentRoute: () => rootRoute,
  component: lazyRouteComponent(() => import('@/features/catalog/CatalogLayout'), 'CatalogLayout'),
});
