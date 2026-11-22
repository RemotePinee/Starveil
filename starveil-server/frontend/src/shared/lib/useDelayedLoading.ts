import { useEffect, useState } from 'react';

/**
 * 查询很快时不要先闪一下骨架：pending 超过 delayMs 才返回 true。
 *
 * 榜单/片库/直播第一次进入会发请求，第二次命中 React Query 缓存；
 * 直接渲染 isLoading 骨架会让“50ms 请求”也闪一帧。延迟阈值只影响视觉，
 * 不影响请求与错误处理。
 */
export function useDelayedLoading(pending: boolean, delayMs = 180): boolean {
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    if (!pending) {
      setVisible(false);
      return;
    }
    const timer = window.setTimeout(() => setVisible(true), delayMs);
    return () => window.clearTimeout(timer);
  }, [pending, delayMs]);

  return pending && visible;
}
