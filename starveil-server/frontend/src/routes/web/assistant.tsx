import { createRoute, redirect } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

/**
 * `/assistant` 只做深链兜底：C 端助手已改为右下 FAB + 浮层，没有独立页面。
 *
 * 直接访问该路径时重定向回首页，并带 openAssistant 标记；
 * App 的 AssistantLayer 读到后自动打开面板——不 404，也不留第二套 UI。
 */
export const assistantRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/assistant',
  beforeLoad: () => {
    throw redirect({ to: '/', search: { assistant: 1 } });
  },
});
