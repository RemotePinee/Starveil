import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { IconContext } from '@phosphor-icons/react';
import { ThemeProvider } from '@/shared/theme/ThemeProvider';
import { FloatingScrollbar } from '@/shared/layout/FloatingScrollbar';
import { DampedScroll } from '@/shared/layout/DampedScroll';
import { router } from './router';
import { queryClient } from './queryClient';

export function App() {
  return (
    <IconContext.Provider value={{ weight: 'bold' }}>
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <RouterProvider router={router} />
          <DampedScroll />
          <FloatingScrollbar />
        </ThemeProvider>
      </QueryClientProvider>
    </IconContext.Provider>
  );
}
