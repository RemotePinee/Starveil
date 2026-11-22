import { useCallback, useEffect, useRef } from 'react';

/**
 * 参考站卡片的按压态：pointerdown 加 is-pressing，抬起后至少保留 90ms。
 * 与 3D 悬停分开，避免把点击反馈塞进 rAF。
 */
export function useCardPress() {
  const cardRef = useRef<HTMLDivElement>(null);
  const timerRef = useRef<number | null>(null);

  const add = useCallback(() => {
    const card = cardRef.current;
    if (!card) return;
    card.classList.add('is-pressing');
    if (timerRef.current) window.clearTimeout(timerRef.current);
    timerRef.current = window.setTimeout(() => {
      timerRef.current = null;
    }, 90);
  }, []);

  const remove = useCallback(() => {
    const card = cardRef.current;
    if (!card) return;
    const apply = () => card.classList.remove('is-pressing');
    if (timerRef.current) {
      timerRef.current = window.setTimeout(apply, 90);
      timerRef.current = null;
    } else {
      apply();
    }
  }, []);

  useEffect(() => {
    return () => {
      if (timerRef.current) window.clearTimeout(timerRef.current);
    };
  }, []);

  return {
    cardRef,
    pressProps: {
      onPointerDown: add,
      onPointerUp: remove,
      onPointerCancel: remove,
      onPointerLeave: remove,
      onDragStart: remove,
    },
  };
}
