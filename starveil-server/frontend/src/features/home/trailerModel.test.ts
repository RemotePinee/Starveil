import { describe, expect, it } from 'vitest';
import {
  centeredStripScrollLeft,
  cleanBlurb,
  formatScore,
  isWideCutout,
  wrapIndex,
} from './trailerModel';

describe('trailerModel', () => {
  it('wraps positive and negative circular indices cleanly', () => {
    expect(wrapIndex(0, 5)).toBe(0);
    expect(wrapIndex(5, 5)).toBe(0);
    expect(wrapIndex(-1, 5)).toBe(4);
    expect(wrapIndex(-6, 5)).toBe(4);
    expect(wrapIndex(2, 0)).toBe(0);
  });

  it('distinguishes crs84e-style wide composite cutouts from subject cutouts', () => {
    expect(isWideCutout(3500, 1300)).toBe(true);
    expect(isWideCutout(1600, 594)).toBe(true);
    expect(isWideCutout(900, 1200)).toBe(false);
    expect(isWideCutout(1000, 1000)).toBe(false);
    expect(isWideCutout(0, 1000)).toBe(false);
  });

  it('cleans placeholder blurbs and formats positive scores', () => {
    expect(cleanBlurb('暂无')).toBe('');
    expect(cleanBlurb('  暂无简介 ')).toBe('');
    expect(cleanBlurb(' 热血群像动作大片 ')).toBe('热血群像动作大片');
    expect(formatScore('0')).toBe('');
    expect(formatScore('')).toBe('');
    expect(formatScore('8.66')).toBe('8.7');
    expect(formatScore('8')).toBe('8.0');
  });

  it('computes centered horizontal scrollLeft only when strip overflows', () => {
    expect(
      centeredStripScrollLeft({
        scrollLeft: 0,
        scrollWidth: 320,
        clientWidth: 320,
        containerLeft: 100,
        itemLeft: 200,
        itemWidth: 80,
      }),
    ).toBeNull();

    // 容器 300 宽、内容 600 宽、当前在 left=0，目标项位于 containerLeft+260 宽 80 -> 需右移使中心对齐 150
    expect(
      centeredStripScrollLeft({
        scrollLeft: 0,
        scrollWidth: 600,
        clientWidth: 300,
        containerLeft: 100,
        itemLeft: 360,
        itemWidth: 80,
      }),
    ).toBe(150);

    // 不得超出 [0, scrollWidth - clientWidth]
    expect(
      centeredStripScrollLeft({
        scrollLeft: 200,
        scrollWidth: 600,
        clientWidth: 300,
        containerLeft: 100,
        itemLeft: 550,
        itemWidth: 80,
      }),
    ).toBe(300);
  });
});
