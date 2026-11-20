import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { validateRankSearch } from '@/features/rank/searchParams';
import { rootRoute } from '@/routes/rootRoute';

export const rankRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/rank',
  validateSearch: validateRankSearch,
  component: lazyRouteComponent(() => import('@/features/rank/RankPage'), 'RankPage'),
});
