import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

/** C 端 AI 找片助手页。入口在顶栏图标，路由独立于片库/详情。 */
export const assistantRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/assistant',
  component: lazyRouteComponent(() => import('@/features/assistant/AssistantPage'), 'AssistantPage'),
});
