import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { fetchTopicDetail } from '@/features/topic/api';
import { rootRoute } from '@/routes/rootRoute';

export const topicRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/topic/$topicId',
  loader: ({ context: { queryClient }, params, preload }) => {
    if (!preload) return;
    void queryClient.prefetchQuery({
      queryKey: ['topic', params.topicId],
      queryFn: () => fetchTopicDetail(params.topicId),
      staleTime: 5 * 60 * 1000,
    });
  },
  component: lazyRouteComponent(() => import('@/features/topic/TopicDetailPage'), 'TopicDetailPage'),
});
