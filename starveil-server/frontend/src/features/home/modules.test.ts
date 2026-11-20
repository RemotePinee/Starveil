import { describe, expect, it } from 'vitest';
import { HOME_MODULES, moduleOrder } from './modules';

describe('moduleOrder', () => {
  it('keeps configured order, dedupes, and drops unknown values', () => {
    expect(moduleOrder(['hot', 'banner', 'hot', 'unknown', 'links'])).toEqual([
      'hot',
      'banner',
      'links',
    ]);
  });

  it('falls back to the full default order when nothing is configured', () => {
    expect(moduleOrder(undefined)).toEqual([...HOME_MODULES]);
    expect(moduleOrder([])).toEqual([...HOME_MODULES]);
    expect(moduleOrder(['unknown'])).toEqual([...HOME_MODULES]);
  });
});
