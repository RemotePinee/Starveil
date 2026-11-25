import { prefersReducedMotion, stepSpring, type SpringState } from './spring';

type ScrollAnim = {
  targetLeft: number;
  state: SpringState;
  rafId: number | null;
  lastTime: number;
  cleanup: () => void;
};

const activeScrolls = new WeakMap<HTMLElement, ScrollAnim>();
const SCROLL_SPRING = { response: 0.42, dampingRatio: 0.94, restDelta: 0.4, restSpeed: 4 };

/**
 * 弹簧阻尼横向滚动：连续快速点击左右翻页箭头时累加目标距离并保持速度连续，
 * 用户一旦用滚轮或触摸介入，立刻让出控制权，绝不抢手势。
 */
export function springScrollBy(el: HTMLElement, deltaX: number) {
  const maxLeft = Math.max(0, el.scrollWidth - el.clientWidth);
  if (maxLeft <= 0) return;

  if (prefersReducedMotion()) {
    el.scrollLeft = Math.min(maxLeft, Math.max(0, el.scrollLeft + deltaX));
    return;
  }

  const existing = activeScrolls.get(el);
  const baseTarget = existing ? existing.targetLeft : el.scrollLeft;
  const nextTarget = Math.min(maxLeft, Math.max(0, baseTarget + deltaX));

  if (existing) {
    existing.targetLeft = nextTarget;
    return;
  }

  const stop = () => {
    const cur = activeScrolls.get(el);
    if (!cur) return;
    if (cur.rafId !== null) cancelAnimationFrame(cur.rafId);
    cur.cleanup();
    activeScrolls.delete(el);
  };

  const interrupt = () => stop();
  el.addEventListener('wheel', interrupt, { passive: true, once: true });
  el.addEventListener('pointerdown', interrupt, { passive: true, once: true });
  el.addEventListener('touchstart', interrupt, { passive: true, once: true });

  const anim: ScrollAnim = {
    targetLeft: nextTarget,
    state: { value: el.scrollLeft, velocity: 0 },
    rafId: null,
    lastTime: performance.now(),
    cleanup: () => {
      el.removeEventListener('wheel', interrupt);
      el.removeEventListener('pointerdown', interrupt);
      el.removeEventListener('touchstart', interrupt);
    },
  };
  activeScrolls.set(el, anim);

  const tick = (now: number) => {
    const dt = (now - anim.lastTime) / 1000;
    anim.lastTime = now;
    const next = stepSpring(anim.state, anim.targetLeft, SCROLL_SPRING, dt || 1 / 60);
    anim.state = { value: next.value, velocity: next.velocity };
    el.scrollLeft = next.value;

    if (next.settled) {
      stop();
      return;
    }
    anim.rafId = requestAnimationFrame(tick);
  };

  anim.rafId = requestAnimationFrame(tick);
}
