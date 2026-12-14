import type { QueryClient } from '@tanstack/react-query';
import { createRootRouteWithContext } from '@tanstack/react-router';
import { WebLayout } from '@/shared/layout/WebLayout';
import { AssistantHost } from '@/features/assistant/AssistantHost';
import { NotFound, RouteError } from './RouteStates';

export type RouterContext = {
  queryClient: QueryClient;
};

/**
 * 根路由：WebLayout 外壳 + 助手层。
 * 通过 RouterContext 注入 queryClient，供各路由在悬停预加载（defaultPreload: 'intent'）时
 * 提前预取接口数据，且不破坏 routes 不能依赖 app 的边界约束。
 */
function RootLayout() {
  return (
    <>
      <WebLayout />
      <AssistantHost />
    </>
  );
}

export const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: RootLayout,
  notFoundComponent: NotFound,
  errorComponent: RouteError,
});
