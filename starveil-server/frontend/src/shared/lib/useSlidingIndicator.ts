import { useCallback, useEffect, useLayoutEffect, useRef } from 'react';

type Options = {
  /** 胶囊（覆盖整个选项背景）或底线（只跟随横向位置与宽度）。 */
  mode?: 'pill' | 'underline';
};

/**
 * 共享滑动指示器（Segmented / Tab / Nav 复用）。
 *
 * 全部位移与尺寸在 DOM 层通过 transform + width 驱动，避免 JSX 写死 px，
 * 也避免 resize 或文字缩放时触发 React 重渲染；首帧和尺寸重算时暂时关掉过渡，
 * 随后在下一帧重新开启，防止初始定位从左角飞入或缩放后卡在旧状态。
 */
export function useSlidingIndicator<TContainer extends HTMLElement = HTMLDivElement>(
  activeKey: string | number | null,
  options: Options = {},
) {
  const mode = options.mode ?? 'pill';
  const containerRef = useRef<TContainer>(null);
  const indicatorRef = useRef<HTMLSpanElement>(null);
  const positionedOnce = useRef(false);
  const enableRafRef = useRef<number | null>(null);

  const measure = useCallback(
    (animate: boolean) => {
      const container = containerRef.current;
      const indicator = indicatorRef.current;
      if (!container || !indicator) return;

      const rawKey = activeKey === null ? null : String(activeKey);
      const escapedKey =
        rawKey === null
          ? null
          : typeof CSS !== 'undefined' && typeof CSS.escape === 'function'
            ? CSS.escape(rawKey)
            : rawKey.replace(/["\\]/g, '\\$&');
      const target = escapedKey === null ? null : container.querySelector<HTMLElement>(`[data-slide-key="${escapedKey}"]`);
      if (!target) {
        indicator.style.opacity = '0';
        positionedOnce.current = false;
        return;
      }

      const suppressTransition = !animate || !positionedOnce.current;
      if (suppressTransition) {
        indicator.dataset.ready = 'false';
      }

      const x = target.offsetLeft;
      const w = target.offsetWidth;
      indicator.style.width = `${w}px`;
      if (mode === 'underline') {
        indicator.style.transform = `translate3d(${x}px, 0, 0)`;
      } else {
        const y = target.offsetTop;
        const h = target.offsetHeight;
        indicator.style.height = `${h}px`;
        indicator.style.transform = `translate3d(${x}px, ${y}px, 0)`;
      }
      indicator.style.opacity = '1';
      positionedOnce.current = true;

      if (suppressTransition) {
        if (enableRafRef.current !== null) cancelAnimationFrame(enableRafRef.current);
        // 强制一次几何读取确保无过渡的即时落位先提交，再恢复后续交互动画
        void indicator.offsetWidth;
        enableRafRef.current = requestAnimationFrame(() => {
          enableRafRef.current = null;
          if (indicatorRef.current) indicatorRef.current.dataset.ready = 'true';
        });
      }
    },
    [activeKey, mode],
  );

  useLayoutEffect(() => {
    measure(positionedOnce.current);
  }, [measure]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    const ro = new ResizeObserver(() => measure(false));
    ro.observe(container);
    Array.from(container.children).forEach((child) => {
      if (child !== indicatorRef.current) ro.observe(child);
    });
    const onResize = () => measure(false);
    window.addEventListener('resize', onResize);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', onResize);
      if (enableRafRef.current !== null) {
        cancelAnimationFrame(enableRafRef.current);
        enableRafRef.current = null;
      }
    };
  }, [measure, activeKey]);

  return { containerRef, indicatorRef };
}
