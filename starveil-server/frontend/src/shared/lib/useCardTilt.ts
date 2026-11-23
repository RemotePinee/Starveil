import { useCallback, useEffect, useRef, type PointerEvent as ReactPointerEvent } from 'react';

type TiltState = {
  hovered: boolean;
  rx: number;
  ry: number;
  scale: number;
  lx: number;
  ly: number;
  targetRx: number;
  targetRy: number;
  targetScale: number;
  targetLx: number;
  targetLy: number;
};

const MAX_TILT = 8;
const HOVER_SCALE = 1.08;
const LERP = 0.1;

/**
 * 参考站卡片的 3D 阻尼悬停：鼠标位置驱动 rotateX/rotateY、缩放与光斑。
 * 支持 tilt: false 模式，仅驱动高光光斑（--lx, --ly, --glow）而不产生位移与倾斜。
 */
export function useCardTilt(options: { tilt?: boolean } = {}) {
  const tiltEnabled = options.tilt ?? true;
  const innerRef = useRef<HTMLDivElement>(null);
  const frameRef = useRef<number | null>(null);
  const clearTimerRef = useRef<number | null>(null);
  const stateRef = useRef<TiltState>({
    hovered: false,
    rx: 0,
    ry: 0,
    scale: 1,
    lx: 50,
    ly: 50,
    targetRx: 0,
    targetRy: 0,
    targetScale: 1,
    targetLx: 50,
    targetLy: 50,
  });

  const stop = useCallback(() => {
    if (frameRef.current !== null) {
      cancelAnimationFrame(frameRef.current);
      frameRef.current = null;
    }
  }, []);

  const render = useCallback(() => {
    const inner = innerRef.current;
    const state = stateRef.current;
    if (!inner) {
      frameRef.current = null;
      return;
    }

    state.rx += (state.targetRx - state.rx) * LERP;
    state.ry += (state.targetRy - state.ry) * LERP;
    state.scale += (state.targetScale - state.scale) * LERP;
    state.lx += (state.targetLx - state.lx) * LERP;
    state.ly += (state.targetLy - state.ly) * LERP;

    inner.style.setProperty('--lx', `${state.lx.toFixed(2)}%`);
    inner.style.setProperty('--ly', `${state.ly.toFixed(2)}%`);
    if (tiltEnabled) {
      inner.style.transform = `rotateX(${state.rx.toFixed(2)}deg) rotateY(${state.ry.toFixed(2)}deg) scale(${state.scale.toFixed(3)})`;
    }

    frameRef.current = requestAnimationFrame(render);
  }, [tiltEnabled]);

  const start = useCallback(() => {
    if (frameRef.current === null) frameRef.current = requestAnimationFrame(render);
  }, [render]);

  const onPointerMove = useCallback(
    (event: ReactPointerEvent<HTMLElement>) => {
      if (event.pointerType !== 'mouse') return;
      const inner = innerRef.current;
      if (!inner) return;
      const bounds = event.currentTarget.getBoundingClientRect();
      const px = (event.clientX - bounds.left) / bounds.width;
      const py = (event.clientY - bounds.top) / bounds.height;
      const state = stateRef.current;
      if (clearTimerRef.current) {
        window.clearTimeout(clearTimerRef.current);
        clearTimerRef.current = null;
      }

      if (!state.hovered) {
        state.hovered = true;
        state.rx = 0;
        state.ry = 0;
        state.scale = 1;
        state.targetScale = HOVER_SCALE;
        inner.style.setProperty('--glow', '1');
      }

      state.targetRx = (0.5 - py) * (MAX_TILT * 2);
      state.targetRy = (px - 0.5) * (MAX_TILT * 2);
      state.targetLx = px * 100;
      state.targetLy = py * 100;
      start();
    },
    [start],
  );

  const onPointerLeave = useCallback(() => {
    const state = stateRef.current;
    if (!state.hovered) return;
    state.hovered = false;
    state.targetRx = 0;
    state.targetRy = 0;
    state.targetScale = 1;
    innerRef.current?.style.setProperty('--glow', '0');
    start();
    if (clearTimerRef.current) window.clearTimeout(clearTimerRef.current);
    clearTimerRef.current = window.setTimeout(() => {
      stop();
      if (innerRef.current) {
        if (tiltEnabled) {
          innerRef.current.style.transform = '';
        }
        innerRef.current.style.setProperty('--glow', '0');
      }
      clearTimerRef.current = null;
    }, 400);
  }, [start, stop, tiltEnabled]);

  useEffect(() => {
    return () => {
      stop();
      if (clearTimerRef.current) window.clearTimeout(clearTimerRef.current);
    };
  }, [stop]);

  return {
    innerRef,
    tiltProps: {
      onPointerMove,
      onPointerLeave,
      onPointerCancel: onPointerLeave,
    },
  };
}
