import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { validateLegalSearch } from '@/features/legal/searchParams';
import { rootRoute } from '@/routes/rootRoute';

export const termsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/terms',
  validateSearch: validateLegalSearch,
  component: lazyRouteComponent(() => import('@/features/legal/TermsPage'), 'TermsPage'),
});
