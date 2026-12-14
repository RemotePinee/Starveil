import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { fetchTopics } from '@/shared/api/community';
import { rootRoute } from '@/routes/rootRoute';

export const topicsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/topic',
  loader: ({ context: { queryClient }, preload }) => {
    if (!preload) return;
    void queryClient.prefetchQuery({
      queryKey: ['topics'],
      queryFn: fetchTopics,
      staleTime: 5 * 60 * 1000,
    });
  },
  component: lazyRouteComponent(() => import('@/features/topic/TopicsPage'), 'TopicsPage'),
});
