import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { fetchRankCatalog } from '@/features/rank/api';
import { validateRankSearch } from '@/features/rank/searchParams';
import { vodKeys } from '@/shared/api/queryKeys';
import { rootRoute } from '@/routes/rootRoute';

export const rankRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/rank',
  validateSearch: validateRankSearch,
  loaderDeps: ({ search }) => search,
  loader: ({ context: { queryClient }, deps, preload }) => {
    if (!preload) return;
    const tab = deps.tab ?? 'list';
    void queryClient.prefetchQuery({
      queryKey: vodKeys.rank(tab),
      queryFn: () => fetchRankCatalog(tab),
      staleTime: 5 * 60 * 1000,
    });
  },
  component: lazyRouteComponent(() => import('@/features/rank/RankPage'), 'RankPage'),
});
