import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { validateSearchParams } from '@/features/search/searchParams';
import { rootRoute } from '@/routes/rootRoute';

export const searchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/search',
  validateSearch: validateSearchParams,
  component: lazyRouteComponent(() => import('@/features/search/SearchPage'), 'SearchPage'),
});
