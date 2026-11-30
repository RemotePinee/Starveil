import { lazy, Suspense } from 'react';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { IconContext } from '@phosphor-icons/react';
import { ThemeProvider } from '@/shared/theme/ThemeProvider';
import { FloatingScrollbar } from '@/shared/layout/FloatingScrollbar';
import { AssistantProvider, useAssistant } from '@/features/assistant/AssistantProvider';
import { AssistantFab } from '@/features/assistant/AssistantFab';
import { router } from './router';
import { queryClient } from './queryClient';

// 面板按需加载：FAB 极薄进主包，点击才拉 chunk（运维要求 index 增幅 ≤5%）
const AssistantPanel = lazy(() =>
  import('@/features/assistant/AssistantPanel').then((m) => ({ default: m.AssistantPanel })),
);

/** 助手层：FAB 常驻 + 面板懒加载。挂在 App 内，路由切换不卸载。 */
function AssistantLayer() {
  const { open, closeAssistant } = useAssistant();
  return (
    <>
      <AssistantFab />
      {open ? (
        <Suspense fallback={null}>
          <AssistantPanel open={open} onClose={closeAssistant} />
        </Suspense>
      ) : null}
    </>
  );
}

export function App() {
  return (
    <IconContext.Provider value={{ weight: 'bold' }}>
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <AssistantProvider>
            <RouterProvider router={router} />
            <FloatingScrollbar />
            <AssistantLayer />
          </AssistantProvider>
        </ThemeProvider>
      </QueryClientProvider>
    </IconContext.Provider>
  );
}
