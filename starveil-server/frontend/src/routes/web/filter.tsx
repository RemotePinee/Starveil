import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { validateCatalogSearch } from '@/features/catalog/searchParams';
import { rootRoute } from '@/routes/rootRoute';

export const filterRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/filter',
  validateSearch: validateCatalogSearch,
  component: lazyRouteComponent(() => import('@/features/catalog/FilterPage'), 'FilterPage'),
});
