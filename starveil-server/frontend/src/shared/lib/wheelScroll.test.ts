import { describe, expect, it } from 'vitest';
import { canConsumeWheelY, normalizeWheelY } from './wheelScroll';

describe('wheelScroll helpers', () => {
  it('normalizes pixel, line and page wheel deltas', () => {
    expect(normalizeWheelY(120, 0, 900)).toBe(120);
    expect(normalizeWheelY(3, 1, 900)).toBe(108);
    expect(normalizeWheelY(1, 2, 1000)).toBe(850);
    expect(normalizeWheelY(0, 0, 900)).toBe(0);
  });

  it('yields only when an inner container can actually scroll in the wheel direction', () => {
    const mid = { scrollHeight: 400, clientHeight: 200, scrollTop: 80 };
    expect(canConsumeWheelY(mid, 'auto', 40)).toBe(true);
    expect(canConsumeWheelY(mid, 'auto', -40)).toBe(true);
    expect(canConsumeWheelY(mid, 'hidden', 40)).toBe(false);

    const atTop = { scrollHeight: 400, clientHeight: 200, scrollTop: 0 };
    expect(canConsumeWheelY(atTop, 'auto', -20)).toBe(false);
    expect(canConsumeWheelY(atTop, 'auto', 20)).toBe(true);

    const atBottom = { scrollHeight: 400, clientHeight: 200, scrollTop: 200 };
    expect(canConsumeWheelY(atBottom, 'scroll', 20)).toBe(false);
    expect(canConsumeWheelY(atBottom, 'scroll', -20)).toBe(true);
  });
});
