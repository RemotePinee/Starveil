import { createRootRoute } from '@tanstack/react-router';
import { WebLayout } from '@/shared/layout/WebLayout';
import { AssistantHost } from '@/features/assistant/AssistantHost';
import { NotFound, RouteError } from './RouteStates';

/**
 * 根路由：WebLayout 外壳 + 助手层。
 *
 * 助手层（FAB + 面板）必须挂在 Router 内部（它读当前路径判断播放页），
 * 但 `shared/layout` 不能依赖 `features`（依赖方向闸门）。
 * 所以在 routes 层包一层 `AssistantHost`，两边职责都不越界。
 */
function RootLayout() {
  return (
    <>
      <WebLayout />
      <AssistantHost />
    </>
  );
}

export const rootRoute = createRootRoute({
  component: RootLayout,
  notFoundComponent: NotFound,
  errorComponent: RouteError,
});
