import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { fetchVodDetail, watchKeys } from '@/shared/api/play';
import { warmImages } from '@/shared/lib/warmImages';
import { rootRoute } from '@/routes/rootRoute';

export const detailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/detail/$vodId',
  loader: ({ context: { queryClient }, params, preload }) => {
    if (!preload) return;
    const id = Number(params.vodId);
    if (!Number.isInteger(id) || id <= 0) return;
    const queryKey = watchKeys.detail(id);
    void queryClient
      .prefetchQuery({
        queryKey,
        queryFn: () => fetchVodDetail(id),
        staleTime: 60 * 1000,
      })
      .then(() => {
        const data = queryClient.getQueryData<Awaited<ReturnType<typeof fetchVodDetail>>>(queryKey);
        if (!data) return;
        warmImages([data.vod_pic_slide || data.vod_pic_banner || data.vod_pic], 1);
      });
  },
  component: lazyRouteComponent(() => import('@/features/detail/DetailPage'), 'DetailPage'),
});
