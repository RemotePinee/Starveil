import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { validateLoginSearch } from '@/features/auth/searchParams';
import { rootRoute } from '@/routes/rootRoute';

export const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  validateSearch: validateLoginSearch,
  component: lazyRouteComponent(() => import('@/features/auth/LoginPage'), 'LoginPage'),
});
