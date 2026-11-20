import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { validateSearch } from '@/features/search/searchParams';
import { rootRoute } from '@/routes/rootRoute';

export const searchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/search',
  validateSearch,
  component: lazyRouteComponent(() => import('@/features/search/SearchPage'), 'SearchPage'),
});
