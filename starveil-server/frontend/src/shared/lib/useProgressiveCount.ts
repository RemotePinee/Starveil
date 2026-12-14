import { useEffect, useState } from 'react';

/**
 * 渐进式挂载超长列表：首帧只挂满一屏以上可见项，下一帧自动补齐剩余项。
 *
 * 目的：消除 TanStack Router `startTransition` 切入片库（42 卡）或榜单（140 卡）时
 * 一次性同步挂载上千 DOM 节点造成的点击延迟；用户视口内首帧完全无缺口。
 */
export function useProgressiveCount(total: number, initialBatch: number): number {
  const [limit, setLimit] = useState(() => Math.min(total, initialBatch));

  useEffect(() => {
    if (total <= limit) {
      if (limit !== total) setLimit(total);
      return;
    }
    const frame = window.requestAnimationFrame(() => setLimit(total));
    return () => window.cancelAnimationFrame(frame);
  }, [total, limit]);

  return Math.min(total, Math.max(limit, initialBatch));
}
