import { useCallback, useEffect, useRef, type PointerEvent as ReactPointerEvent } from 'react';
import { prefersReducedMotion, stepSpring, type SpringState } from './spring';

type TiltState = {
  hovered: boolean;
  rx: SpringState;
  ry: SpringState;
  scale: SpringState;
  lx: SpringState;
  ly: SpringState;
  targetRx: number;
  targetRy: number;
  targetScale: number;
  targetLx: number;
  targetLy: number;
};

const MAX_TILT = 6;
const HOVER_SCALE = 1.05;
const TILT_SPRING = { response: 0.16, dampingRatio: 0.84, restDelta: 0.005, restSpeed: 0.05 };
const SCALE_SPRING = { response: 0.15, dampingRatio: 0.86, restDelta: 0.0008, restSpeed: 0.005 };
const GLOW_SPRING = { response: 0.1, dampingRatio: 0.92, restDelta: 0.05, restSpeed: 0.2 };
const BOUNDS_STALE_MS = 250;

/**
 * 卡片 3D 弹簧悬停：以二阶阻尼弹簧替代线性插值，保留进出瞬间速度，
 * 仅在活跃悬停期间提升合成层，静止后立即释放 rAF 与 will-change。
 */
export function useCardTilt(options: { tilt?: boolean } = {}) {
  const tiltEnabled = options.tilt ?? true;
  const innerRef = useRef<HTMLDivElement>(null);
  const frameRef = useRef<number | null>(null);
  const lastTimeRef = useRef<number>(0);
  const boundsRef = useRef<DOMRect | null>(null);
  const boundsAtRef = useRef<number>(0);
  const stateRef = useRef<TiltState>({
    hovered: false,
    rx: { value: 0, velocity: 0 },
    ry: { value: 0, velocity: 0 },
    scale: { value: 1, velocity: 0 },
    lx: { value: 50, velocity: 0 },
    ly: { value: 50, velocity: 0 },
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
    innerRef.current?.classList.remove('is-tilting');
  }, []);

  const render = useCallback(
    (now: number) => {
      const inner = innerRef.current;
      const state = stateRef.current;
      if (!inner) {
        frameRef.current = null;
        return;
      }

      const dt = (now - lastTimeRef.current) / 1000 || 1 / 60;
      lastTimeRef.current = now;

      const reduced = prefersReducedMotion();
      const lx = stepSpring(state.lx, state.targetLx, GLOW_SPRING, dt);
      const ly = stepSpring(state.ly, state.targetLy, GLOW_SPRING, dt);
      state.lx = { value: lx.value, velocity: lx.velocity };
      state.ly = { value: ly.value, velocity: ly.velocity };

      inner.style.setProperty('--lx', `${lx.value.toFixed(2)}%`);
      inner.style.setProperty('--ly', `${ly.value.toFixed(2)}%`);

      let settled = lx.settled && ly.settled;
      if (tiltEnabled && !reduced) {
        const rx = stepSpring(state.rx, state.targetRx, TILT_SPRING, dt);
        const ry = stepSpring(state.ry, state.targetRy, TILT_SPRING, dt);
        const scale = stepSpring(state.scale, state.targetScale, SCALE_SPRING, dt);
        state.rx = { value: rx.value, velocity: rx.velocity };
        state.ry = { value: ry.value, velocity: ry.velocity };
        state.scale = { value: scale.value, velocity: scale.velocity };
        settled = settled && rx.settled && ry.settled && scale.settled;

        if (!state.hovered && rx.settled && ry.settled && scale.settled) {
          inner.style.transform = '';
        } else {
          inner.style.transform =
            `rotateX(${rx.value.toFixed(2)}deg) rotateY(${ry.value.toFixed(2)}deg) ` +
            `scale(${scale.value.toFixed(4)})`;
        }
      }

      if (settled) {
        frameRef.current = null;
        if (!state.hovered) {
          inner.style.setProperty('--glow', '0');
          inner.classList.remove('is-tilting');
          if (tiltEnabled) inner.style.transform = '';
        }
        return;
      }

      frameRef.current = requestAnimationFrame(render);
    },
    [tiltEnabled],
  );

  const start = useCallback(() => {
    if (frameRef.current === null) {
      lastTimeRef.current = performance.now();
      frameRef.current = requestAnimationFrame(render);
    }
  }, [render]);

  const applyPointer = useCallback(
    (event: ReactPointerEvent<HTMLElement>, refreshBounds: boolean) => {
      if (event.pointerType !== 'mouse') return;
      const inner = innerRef.current;
      if (!inner) return;
      const now = performance.now();
      let bounds = boundsRef.current;
      if (refreshBounds || !bounds || now - boundsAtRef.current > BOUNDS_STALE_MS) {
        bounds = event.currentTarget.getBoundingClientRect();
        boundsRef.current = bounds;
        boundsAtRef.current = now;
      }
      if (bounds.width <= 0 || bounds.height <= 0) return;

      const px = Math.min(1, Math.max(0, (event.clientX - bounds.left) / bounds.width));
      const py = Math.min(1, Math.max(0, (event.clientY - bounds.top) / bounds.height));
      const state = stateRef.current;

      if (!state.hovered) {
        state.hovered = true;
        state.targetScale = HOVER_SCALE;
        if (tiltEnabled && !prefersReducedMotion()) inner.classList.add('is-tilting');
        inner.style.setProperty('--glow', '1');
      }

      state.targetRx = (0.5 - py) * (MAX_TILT * 2);
      state.targetRy = (px - 0.5) * (MAX_TILT * 2);
      state.targetLx = px * 100;
      state.targetLy = py * 100;
      start();
    },
    [start, tiltEnabled],
  );

  const onPointerEnter = useCallback(
    (event: ReactPointerEvent<HTMLElement>) => applyPointer(event, true),
    [applyPointer],
  );

  const onPointerMove = useCallback(
    (event: ReactPointerEvent<HTMLElement>) => applyPointer(event, false),
    [applyPointer],
  );

  const onPointerLeave = useCallback(() => {
    boundsRef.current = null;
    const state = stateRef.current;
    if (!state.hovered) return;
    state.hovered = false;
    state.targetRx = 0;
    state.targetRy = 0;
    state.targetScale = 1;
    innerRef.current?.style.setProperty('--glow', '0');
    start();
  }, [start]);

  useEffect(() => stop, [stop]);

  return {
    innerRef,
    tiltProps: {
      onPointerEnter,
      onPointerMove,
      onPointerLeave,
      onPointerCancel: onPointerLeave,
    },
  };
}
