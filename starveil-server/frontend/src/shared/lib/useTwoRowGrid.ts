import { useEffect, useState, type CSSProperties } from 'react';

export function basePosterCols(width: number): number {
  if (width >= 1360) return 7;
  if (width >= 1140) return 6;
  if (width >= 900) return 5;
  if (width >= 680) return 4;
  if (width >= 480) return 3;
  return 2;
}

/** 计算「始终两行占满」网格所需的列数、显示上限与样式类。 */
export function resolveTwoRowGrid(count: number, viewportWidth: number) {
  const baseCols = basePosterCols(viewportWidth);
  if (count >= baseCols * 2) {
    return {
      className: 'sf-poster-grid is-two-rows',
      style: undefined as CSSProperties | undefined,
      limit: baseCols * 2,
    };
  }
  if (count >= 4) {
    const cols = Math.max(2, Math.floor(count / 2));
    return {
      className: 'sf-poster-grid',
      style: { gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))` } as CSSProperties,
      limit: cols * 2,
    };
  }
  return {
    className: 'sf-poster-grid is-two-rows',
    style: undefined as CSSProperties | undefined,
    limit: count,
  };
}

/** 响应式锁定两行网格：常规数量走纯 CSS 断点隐藏多余卡片；极少片库时自适应缩小列数，仍占满两行。 */
export function useTwoRowGrid(count: number) {
  const [width, setWidth] = useState(() => (typeof window === 'undefined' ? 1440 : window.innerWidth));

  useEffect(() => {
    const onResize = () => setWidth(window.innerWidth);
    window.addEventListener('resize', onResize, { passive: true });
    return () => window.removeEventListener('resize', onResize);
  }, []);

  return resolveTwoRowGrid(count, width);
}
