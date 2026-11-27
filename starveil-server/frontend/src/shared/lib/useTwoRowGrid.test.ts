import { describe, expect, it } from 'vitest';
import { basePosterCols, resolveTwoRowGrid } from './useTwoRowGrid';

describe('resolveTwoRowGrid', () => {
  it('locks grid to exact 2 * cols across all responsive breakpoints', () => {
    expect(basePosterCols(1440)).toBe(7);
    expect(resolveTwoRowGrid(20, 1440)).toMatchObject({ className: 'sf-poster-grid is-two-rows', limit: 14 });
    expect(resolveTwoRowGrid(20, 1280)).toMatchObject({ className: 'sf-poster-grid is-two-rows', limit: 12 });
    expect(resolveTwoRowGrid(20, 1024)).toMatchObject({ className: 'sf-poster-grid is-two-rows', limit: 10 });
    expect(resolveTwoRowGrid(20, 768)).toMatchObject({ className: 'sf-poster-grid is-two-rows', limit: 8 });
    expect(resolveTwoRowGrid(20, 540)).toMatchObject({ className: 'sf-poster-grid is-two-rows', limit: 6 });
    expect(resolveTwoRowGrid(20, 375)).toMatchObject({ className: 'sf-poster-grid is-two-rows', limit: 4 });
  });

  it('shrinks columns cleanly when total items < 2 * cols to avoid partial row 2', () => {
    const res = resolveTwoRowGrid(11, 1440);
    expect(res.className).toBe('sf-poster-grid');
    expect(res.limit).toBe(10);
    expect(res.style).toEqual({ gridTemplateColumns: 'repeat(5, minmax(0, 1fr))' });
  });
});
