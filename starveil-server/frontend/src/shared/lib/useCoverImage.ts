import { useCallback, useEffect, useRef, useState } from 'react';

/**
 * 统一的图片容错与主图/兜底图切换状态：
 * - 先尝试 primary（通常是横图 vod_pic_slide），失败或 0 宽加载再降级到 secondary（竖图 vod_pic）；
 * - 若全部候选均为空或加载失败，通知调用方一次（首页可据此整张隐藏卡片，杜绝占位灰块露出）。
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
    (naturalWidth: number) => {
      if (naturalWidth === 0) handleError();
    },
    [handleError],
  );

  // 无可用图片地址或浏览器从缓存里瞬间读出坏图（complete && naturalWidth === 0）时同步标记。
  useEffect(() => {
    if (!cover) {
      notifyOnce();
      return;
    }
    const el = imgRef.current;
    if (el && el.complete && el.naturalWidth === 0) {
      handleError();
    }
  }, [cover, handleError, notifyOnce]);

  return {
    imgRef,
    cover,
    showImage,
    onError: handleError,
    onLoad: (event: React.SyntheticEvent<HTMLImageElement>) => handleLoad(event.currentTarget.naturalWidth),
  };
}
