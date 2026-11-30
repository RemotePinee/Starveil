import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { IconContext } from '@phosphor-icons/react';
import { ThemeProvider } from '@/shared/theme/ThemeProvider';
import { FloatingScrollbar } from '@/shared/layout/FloatingScrollbar';
import { AssistantProvider } from '@/features/assistant/AssistantProvider';
import { router } from './router';
import { queryClient } from './queryClient';

/*
 * 注意：助手层（FAB + 面板）不在这里挂。
 * 它用 useRouterState 读当前路径，必须在 RouterProvider 内部，
 * 否则首屏报 "Cannot read properties of null (reading 'stores')" 白屏。
 * 实际挂在 WebLayout（rootRoute 的 component）里。
 */
export function App() {
  return (
    <IconContext.Provider value={{ weight: 'bold' }}>
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <AssistantProvider>
            <RouterProvider router={router} />
            <FloatingScrollbar />
          </AssistantProvider>
        </ThemeProvider>
      </QueryClientProvider>
    </IconContext.Provider>
  );
}
