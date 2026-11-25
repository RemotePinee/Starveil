import { describe, expect, it } from 'vitest';
import { stepSpring, type SpringState } from './spring';

describe('spring physics', () => {
  it('converges and settles cleanly to target without infinite oscillation', () => {
    let state: SpringState & { settled?: boolean } = { value: 0, velocity: 0 };
    const params = { response: 0.32, dampingRatio: 0.85, restDelta: 0.001, restSpeed: 0.001 };

    let steps = 0;
    while (steps < 300) {
      const next = stepSpring(state, 10, params, 1 / 60);
      state = next;
      steps += 1;
      if (next.settled) break;
    }

    expect(state.settled).toBe(true);
    expect(state.value).toBe(10);
    expect(state.velocity).toBe(0);
    expect(steps).toBeLessThan(120);
  });

  it('preserves velocity continuously when target reverses mid-flight', () => {
    const params = { response: 0.35, dampingRatio: 0.8 };
    let state: SpringState = { value: 0, velocity: 0 };

    for (let i = 0; i < 6; i += 1) {
      state = stepSpring(state, 100, params, 1 / 60);
    }
    expect(state.velocity).toBeGreaterThan(0);

    // 反向切换目标后，下一帧不会瞬移回原点，速度仍保持平滑过渡
    const reversed = stepSpring(state, 0, params, 1 / 60);
    expect(reversed.value).toBeGreaterThan(0);
    expect(reversed.velocity).toBeLessThan(state.velocity);
  });

  it('produces slight natural overshoot when underdamped (< 1) and stays monotonic at critical damping', () => {
    const under = { response: 0.28, dampingRatio: 0.65, restDelta: 0.001, restSpeed: 0.001 };
    const critical = { response: 0.28, dampingRatio: 1.0, restDelta: 0.001, restSpeed: 0.001 };

    let underPeak = 0;
    let s1: SpringState = { value: 0, velocity: 0 };
    for (let i = 0; i < 90; i += 1) {
      s1 = stepSpring(s1, 1, under, 1 / 60);
      if (s1.value > underPeak) underPeak = s1.value;
    }

    let criticalPeak = 0;
    let s2: SpringState = { value: 0, velocity: 0 };
    for (let i = 0; i < 90; i += 1) {
      s2 = stepSpring(s2, 1, critical, 1 / 60);
      if (s2.value > criticalPeak) criticalPeak = s2.value;
    }

    expect(underPeak).toBeGreaterThan(1.01);
    expect(criticalPeak).toBeLessThanOrEqual(1.005);
  });
});
