import { createRoot } from 'react-dom/client';
import { IconContext } from '@phosphor-icons/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { router } from '@/router';
import { ConfirmProvider } from '@/components/ui/ConfirmDialog';
import { ToastHost } from '@/components/ui/Toast';
import { applyTheme, resolveInitialTheme } from '@/lib/theme';
import '@/styles/global.css';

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
      // 后台数据以"够新"为准：30 秒内复用，切页不重复打接口。
      staleTime: 30_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
});

/*
 * 这里没有 StrictMode：它会 mount→unmount→mount 双跑一次 effect，
 * 而 cobe 的 WebGL 画布不接受同一个 canvas 被初始化两次，双挂载会让
 * 地球永远不出现（画布停在 300×150、opacity 0）。
 * 只有 dev 会双跑，生产构建没有这个行为——但保留 StrictMode 就得让地球上不了线，
 * 取舍放在这里说明清楚，而不是默默删掉。
 */
/*
 * 空闲时把后台几个高频页的 chunk 先下好。
 *
 * 后台是路由级 code splitting：每个页面一个独立 JS。用户第一次点「采集」「概览」
 * 时才开始下载，表现为"点了一两秒没反应"。这里在首屏渲染完、浏览器空闲时预热，
 * 代价是几十 KB 的后台带宽，换来的是点击即渲染（配合 router 的 pendingMs: 0）。
 *
 * 不用 requestIdleCallback 兜底 400ms：Safari 至今没有这个 API。
 */
const idle: (cb: () => void) => void =
  typeof window.requestIdleCallback === 'function'
    ? (cb) => window.requestIdleCallback(cb, { timeout: 1500 })
    : (cb) => void window.setTimeout(cb, 400);

idle(() => {
  for (const to of ['/', '/collect', '/home', '/release', '/push', '/trailer'] as const) {
    void router.preloadRoute({ to });
  }
});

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
