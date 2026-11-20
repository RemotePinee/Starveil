import { QueryClient } from '@tanstack/react-query';

/**
 * 服务端状态默认按“够新”处理；用户态页面接入后单独把 staleTime 设为 0。
 * GET 允许一次重试，写操作不自动重试（避免重复下单/重复提交）。
 */
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 5 * 60 * 1000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
});
