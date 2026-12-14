import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';

export const IMG_FADE_CLASS = 'sf-img-fade';

/**
 * 统一的图片容错与零重渲染渐显：
 * - 先尝试 primary（横图 vod_pic_slide），失败或 0 宽加载再降级到 secondary（竖图 vod_pic）；
 * - 显影切换（`is-loaded` / `is-instant`）直接操作 DOM `classList`，不触发 React state 重渲染，
 *   彻底避免列表页 42~140 张海报在 `useLayoutEffect` 中二次同步重渲染拖慢切页；
 * - 命中浏览器缓存的图片同步加 `is-instant is-loaded` 零闪烁立显，未缓存图片加载后平滑淡入。
 */
export function useCoverImage(primary?: string, secondary?: string, onExhausted?: () => void) {
  const [fallbackActive, setFallbackActive] = useState(false);
  const [broken, setBroken] = useState(false);
  const imgRef = useRef<HTMLImageElement>(null);
  const notifiedRef = useRef(false);
  const callbackRef = useRef(onExhausted);
  callbackRef.current = onExhausted;

  useEffect(() => {
    setFallbackActive(false);
    setBroken(false);
    notifiedRef.current = false;
  }, [primary, secondary]);

  const cover = (!fallbackActive && primary ? primary : secondary) || '';
  const showImage = Boolean(cover) && !broken;

  const notifyOnce = useCallback(() => {
    if (notifiedRef.current) return;
    notifiedRef.current = true;
    callbackRef.current?.();
  }, []);

  const handleError = useCallback(() => {
    if (!fallbackActive && primary && secondary && primary !== secondary) {
      setFallbackActive(true);
      return;
    }
    setBroken(true);
    notifyOnce();
  }, [fallbackActive, notifyOnce, primary, secondary]);

  const handleLoad = useCallback(
    (el: HTMLImageElement) => {
      if (el.naturalWidth === 0) {
        handleError();
        return;
      }
      el.classList.remove('is-instant');
      el.classList.add('is-loaded');
    },
    [handleError],
  );

  // 首帧绘制前同步写 DOM class：缓存命中零过渡立显，未命中静待 onLoad 平滑淡入（零 React 重渲染）。
  useLayoutEffect(() => {
    if (!cover) {
      notifyOnce();
      return;
    }
    const el = imgRef.current;
    if (!el) return;
    if (el.complete) {
      if (el.naturalWidth > 0) {
        el.classList.add('is-instant', 'is-loaded');
        return;
      }
      handleError();
      return;
    }
    el.classList.remove('is-instant', 'is-loaded');
  }, [cover, handleError, notifyOnce]);

  return {
    imgRef,
    cover,
    showImage,
    onError: handleError,
    onLoad: (event: React.SyntheticEvent<HTMLImageElement>) => handleLoad(event.currentTarget),
  };
}
