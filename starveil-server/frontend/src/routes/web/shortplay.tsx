import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { configKeys } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import type { Startup } from '@/shared/api/types';
import { fetchVodPage } from '@/shared/api/vod';
import { rootRoute } from '@/routes/rootRoute';

const PAGE_SIZE = 42;

export const shortplayRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/shortplay',
  loader: ({ context: { queryClient }, preload }) => {
    if (!preload) return;
    const startup = queryClient.getQueryData<Startup>(configKeys.startup());
    if (!startup) return;
    const types = startup.shortplay_types ?? [];
    const fallbackId = startup.shortplay_type_id ?? 0;
    const categoryIds = (startup.shortplay_categories ?? []).flatMap((item) => [
      item.id,
      ...(item.children ?? []).map((child) => child.id),
    ]);
    const configured = types.length > 0 || fallbackId > 0 || categoryIds.length > 0;
    if (!configured) return;

    const typeIds =
      types.length > 0 ? types.map((item) => item.type_id).join(',') : categoryIds.join(',');
    void queryClient.prefetchQuery({
      queryKey: vodKeys.list({ shortplay: typeIds || fallbackId, page: 1, limit: PAGE_SIZE }),
      queryFn: ({ signal }) =>
        fetchVodPage(
          { type_ids: typeIds || undefined, type: typeIds ? undefined : fallbackId, page: 1, limit: PAGE_SIZE },
          signal,
        ),
      staleTime: 3 * 60 * 1000,
    });
  },
  component: lazyRouteComponent(() => import('@/features/shortplay/ShortPlayPage'), 'ShortPlayPage'),
});
