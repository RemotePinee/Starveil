/**
 * 二阶阻尼弹簧积分器（借鉴 Respring / UIKit CASpringAnimation 运动模型）。
 *
 * 与固定 LERP 的区别：保留瞬时速度，连续改变目标值（例如鼠标快速扫过卡片、
 * 中途撤回、快速连点切换）时运动轨迹光滑连续，不会突然折返或瞬移。
 */

export type SpringState = {
  value: number;
  velocity: number;
};

export type SpringParams = {
  /** 响应时间（秒），越小越跟手，典型值 0.25 ~ 0.55。 */
  response: number;
  /** 阻尼比：1 为临界阻尼（无回弹），< 1 轻微过冲弹跳（0.72 ~ 0.88）。 */
  dampingRatio: number;
  /** 判定静止的位置容差。 */
  restDelta?: number;
  /** 判定静止的速度容差。 */
  restSpeed?: number;
};

const MAX_STEP_SEC = 1 / 60;
const MAX_DT_SEC = 0.05;
const TWO_PI = Math.PI * 2;

/**
 * 推进一步弹簧状态；超过单帧步长时拆分成稳定子步，避免高延迟帧发散。
 * 若位置与速度均落入静止阈值，直接对齐到 target 并清零速度。
 */
export function stepSpring(
  current: SpringState,
  target: number,
  params: SpringParams,
  dtSeconds: number,
): SpringState & { settled: boolean } {
  const restDelta = params.restDelta ?? 0.001;
  const restSpeed = params.restSpeed ?? 0.001;
  const dt = Math.min(Math.max(dtSeconds, 0), MAX_DT_SEC);

  const response = Math.max(params.response, 0.05);
  const dampingRatio = Math.max(params.dampingRatio, 0.1);
  const omega = TWO_PI / response;
  const stiffness = omega * omega;
  const damping = 2 * dampingRatio * omega;

  let value = current.value;
  let velocity = current.velocity;
  let remaining = dt;

  while (remaining > 0) {
    const step = Math.min(remaining, MAX_STEP_SEC);
    const displacement = value - target;
    const accel = -stiffness * displacement - damping * velocity;
    velocity += accel * step;
    value += velocity * step;
    remaining -= step;
  }

  const nearTarget = Math.abs(target - value) <= restDelta;
  const nearRest = Math.abs(velocity) <= restSpeed;
  if (nearTarget && nearRest) {
    return { value: target, velocity: 0, settled: true };
  }
  return { value, velocity, settled: false };
}

/** 运行时检查用户是否开启「减弱动态效果」。 */
export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}
