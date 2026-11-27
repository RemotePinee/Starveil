import { useEffect } from 'react';
import { prefersReducedMotion, stepSpring, type SpringState } from '@/shared/lib/spring';
import { canConsumeWheelY, normalizeWheelY } from '@/shared/lib/wheelScroll';

/**
 * 临界阻尼参数：dampingRatio = 1 无回弹过冲，response = 0.34s 提供跟手且有质感的阻尼滑行，
 * 让鼠标滚轮的台阶感转为细腻电影级平滑滚动，同时保留移动端的原生惯性手势。
 */
const PAGE_SCROLL_SPRING = {
  response: 0.34,
  dampingRatio: 1.0,
  restDelta: 0.45,
  restSpeed: 4,
};

/** 判定“非本控制器发起的外部滚动”的位置偏差阈值（避开高 DPI 亚像素舍入误差）。 */
const EXTERNAL_SCROLL_EPSILON_PX = 3;

function hasScrollableAncestor(target: EventTarget | null, deltaY: number): boolean {
  let node = target instanceof Element ? target : null;
  const root = document.documentElement;
  while (node && node !== root && node !== document.body) {
    if (node.tagName === 'SELECT' || node.tagName === 'TEXTAREA') return true;
    const style = window.getComputedStyle(node);
    if (canConsumeWheelY(node, style.overflowY, deltaY)) return true;
    node = node.parentElement;
  }
  return false;
}

/**
 * 全站滚轮阻尼平滑控制器：
 * - 仅接管未已被内部组件消费、无修饰键的纵向滚轮；
 * - 一旦用户拖拽悬浮滚动条、按键盘翻页或路由瞬时恢复位置，立刻让出控制权绝不抢手势。
 */
export function DampedScroll() {
  useEffect(() => {
    const doc = document.documentElement;
    let rafId = 0;
    let running = false;
    let targetY = window.scrollY;
    let lastWrittenY = window.scrollY;
    let lastTime = 0;
    let spring: SpringState = { value: window.scrollY, velocity: 0 };

    const stop = () => {
      if (rafId !== 0) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
      }
      running = false;
      spring.velocity = 0;
    };

    const tick = (now: number) => {
      const elapsed = (now - lastTime) / 1000;
      const dt = Math.min(elapsed > 0 ? elapsed : 1 / 60, 0.05);
      lastTime = now;
      const maxScroll = Math.max(0, doc.scrollHeight - window.innerHeight);
      const clampedTarget = Math.min(maxScroll, Math.max(0, targetY));
      const next = stepSpring(spring, clampedTarget, PAGE_SCROLL_SPRING, dt);
      spring = { value: next.value, velocity: next.velocity };

      const appliedY = Math.min(maxScroll, Math.max(0, next.value));
      window.scrollTo(0, appliedY);
      // 浏览器异步派发 scroll 事件时 window.scrollY 会落在刚刚写入的位置（受 DPR 舍入影响）；
      // 只有真正由滚动条拖拽或路由跳转拉离该位置，才判定为外部接管并停掉弹簧。
      lastWrittenY = window.scrollY;

      if (next.settled) {
        stop();
        return;
      }
      rafId = window.requestAnimationFrame(tick);
    };

    const onWheel = (event: WheelEvent) => {
      if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return;
      if (prefersReducedMotion()) return;
      if (document.body.style.overflow === 'hidden' || document.fullscreenElement) return;
      if (Math.abs(event.deltaX) > Math.abs(event.deltaY)) return;

      const delta = normalizeWheelY(event.deltaY, event.deltaMode, window.innerHeight);
      if (delta === 0) return;
      if (hasScrollableAncestor(event.target, delta)) return;

      const maxScroll = Math.max(0, doc.scrollHeight - window.innerHeight);
      if (maxScroll <= 0) return;

      const currentY = window.scrollY;
      // 已经抵顶/抵底时不再强行拦截，保持浏览器边缘与交互状态自然响应
      if (!running && ((delta < 0 && currentY <= 0) || (delta > 0 && currentY >= maxScroll - 0.5))) {
        return;
      }

      event.preventDefault();
      if (!running) {
        running = true;
        spring = { value: currentY, velocity: 0 };
        targetY = currentY;
        lastWrittenY = currentY;
        lastTime = performance.now();
        rafId = window.requestAnimationFrame(tick);
      }
      targetY = Math.min(maxScroll, Math.max(0, targetY + delta));
    };

    const onExternalScroll = () => {
      if (!running) return;
      if (Math.abs(window.scrollY - lastWrittenY) > EXTERNAL_SCROLL_EPSILON_PX) {
        stop();
      }
    };

    const onInterrupt = () => {
      if (running) stop();
    };

    window.addEventListener('wheel', onWheel, { passive: false });
    window.addEventListener('scroll', onExternalScroll, { passive: true });
    window.addEventListener('pointerdown', onInterrupt, { passive: true });
    window.addEventListener('touchstart', onInterrupt, { passive: true });
    window.addEventListener('keydown', onInterrupt, { passive: true });
    window.addEventListener('resize', onInterrupt, { passive: true });

    return () => {
      stop();
      window.removeEventListener('wheel', onWheel);
      window.removeEventListener('scroll', onExternalScroll);
      window.removeEventListener('pointerdown', onInterrupt);
      window.removeEventListener('touchstart', onInterrupt);
      window.removeEventListener('keydown', onInterrupt);
      window.removeEventListener('resize', onInterrupt);
    };
  }, []);

  return null;
}
