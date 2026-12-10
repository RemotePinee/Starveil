import { createRoot } from 'react-dom/client';
import { IconContext } from '@phosphor-icons/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { router } from '@/router';
import { ConfirmProvider } from '@/components/ui/ConfirmDialog';
import { ToastHost } from '@/components/ui/Toast';
import { applyTheme, resolveInitialTheme } from '@/lib/theme';
import '@/styles/global.css';

/*
 * 发版后旧 chunk 会 404：页面还停在旧 index.html，预加载下一屏时才失败。
 * Vite 在预加载失败时抛 vite:preloadError，这里拦下来刷新一次拿新 index；
 * sessionStorage 记一次，避免真断网时无限刷新。
 */
window.addEventListener('vite:preloadError', (event) => {
  event.preventDefault();
  if (sessionStorage.getItem('starveil-admin-chunk-reload') === '1') return;
  sessionStorage.setItem('starveil-admin-chunk-reload', '1');
  window.location.reload();
});

// 首屏先应用主题，避免深色用户在加载瞬间看到白屏闪烁。
applyTheme(resolveInitialTheme());

/*
 * react-query 的接入范围（不是"装了不用"）：
 * - src/features/dashboard/DashboardPage.tsx  ['dashboard']  一次取回 5 个总览接口
 * - src/features/resources/ResourcePage.tsx   ['resource', …] 列表 + 写操作后 invalidate
 * - src/features/settings/SettingsPage.tsx    ['settings']    与编排页共享同一份设置
 * - src/features/home/ComposePage.tsx         ['compose']     settings + 首页三张表
 * - src/components/shell/FooterStrip.tsx      ['footer']      底部状态条的两个真实指标
 * 新页面取数请直接用 useQuery，不要再写 useState + useEffect + 手动 catch。
 */
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // 后台数据以"够新"为准：30 秒内复用、10 分钟内保活，切页回跳秒开不重打接口。
      staleTime: 30_000,
      gcTime: 10 * 60_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
});

/*
 * 发版切换静态目录后，已打开旧标签页里的路由表可能引用上一个版本的懒加载 chunk。
 * 捕获 Vite 的 preloadError 后刷新一次页面，拿最新的 index.html 与资源映射，避免点击导航报错页。
 * 用 sessionStorage 做单次兜底，防止网络彻底断开时死循环刷新。
 */
window.addEventListener('vite:preloadError', () => {
  const key = 'sf_admin_chunk_reloaded';
  if (sessionStorage.getItem(key)) return;
  sessionStorage.setItem(key, '1');
  window.location.reload();
});

const idle: (cb: () => void) => void =
  typeof window.requestIdleCallback === 'function'
    ? (cb) => window.requestIdleCallback(cb, { timeout: 1500 })
    : (cb) => void window.setTimeout(cb, 400);

if (!window.location.pathname.endsWith('/login')) {
  idle(() => {
    for (const to of ['/', '/content', '/categories', '/collect', '/home', '/orders', '/users', '/backdrop'] as const) {
      void router.preloadRoute({ to });
    }
  });
}

createRoot(document.getElementById('root')!).render(
  /*
   * 图标统一 `bold`：后台信息密度高、字号小，细线图标在 14~16px 下容易糊成灰点；
   * bold 的笔画更实、端点圆润，和这套"药丸 + 圆角"的版式对得上。
   * 放在入口一处，页面里不用逐个传 weight。
   */
  <IconContext.Provider value={{ weight: 'bold' }}>
    <QueryClientProvider client={queryClient}>
      {/* 全局弹层：确认弹窗 + 右下角提示。行内提示一律改走 toast */}
      <ToastHost>
        <ConfirmProvider>
          <RouterProvider router={router} />
        </ConfirmProvider>
      </ToastHost>
    </QueryClientProvider>
  </IconContext.Provider>,
);
