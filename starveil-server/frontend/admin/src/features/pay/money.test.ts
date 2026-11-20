import { describe, expect, it } from 'vitest';
import { centsToYuan, yuanText } from './money';

describe('金额换算（分 → 元）', () => {
  it('按两位小数展示，不足一元补零', () => {
    expect(centsToYuan(0)).toBe('0.00');
    expect(centsToYuan(1)).toBe('0.01');
    expect(centsToYuan(100)).toBe('1.00');
    expect(centsToYuan(2990)).toBe('29.90');
    expect(centsToYuan(12345)).toBe('123.45');
  });

  it('缺失与非法值不伪装成 0 元', () => {
    expect(centsToYuan(null)).toBeNull();
    expect(centsToYuan(undefined)).toBeNull();
    expect(centsToYuan(Number.NaN)).toBeNull();
    expect(centsToYuan(Number.POSITIVE_INFINITY)).toBeNull();
    expect(yuanText(null)).toBe('—');
    expect(yuanText(undefined)).toBe('—');
  });

  it('负数是冲正/退款的场景，照实带符号', () => {
    expect(centsToYuan(-500)).toBe('-5.00');
    expect(yuanText(-500)).toBe('¥-5.00');
  });

  it('yuanText 补上币种前缀', () => {
    expect(yuanText(0)).toBe('¥0.00');
    expect(yuanText(2990)).toBe('¥29.90');
  });
});
