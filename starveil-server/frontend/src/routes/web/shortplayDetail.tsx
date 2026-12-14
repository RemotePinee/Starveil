import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { fetchShortPlayDetail } from '@/features/shortplay/api';
import { rootRoute } from '@/routes/rootRoute';

export const shortplayDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/shortplay/$vodId',
  loader: ({ context: { queryClient }, params, preload }) => {
    if (!preload) return;
    const id = Number(params.vodId);
    if (!Number.isInteger(id) || id <= 0) return;
    void queryClient.prefetchQuery({
      queryKey: ['shortplay', 'detail', id],
      queryFn: () => fetchShortPlayDetail(id),
      staleTime: 3 * 60 * 1000,
    });
  },
  component: lazyRouteComponent(() => import('@/features/shortplay/ShortPlayDetailPage'), 'ShortPlayDetailPage'),
});
