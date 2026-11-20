import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { validateCatalogSearch } from '@/features/catalog/searchParams';
import { rootRoute } from '@/routes/rootRoute';

export const typeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/type/$typeId',
  validateSearch: validateCatalogSearch,
  component: lazyRouteComponent(() => import('@/features/catalog/TypePage'), 'TypePage'),
});
