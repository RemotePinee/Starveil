import { describe, expect, it } from 'vitest';
import type { VodType } from '@/shared/api/types';
import { buildFilterRows } from './filters';

const types: VodType[] = [
  {
    type_id: 1,
    type_name: '电影',
    type_pid: 0,
    extend: { area: ['中国', '日本'], year: ['2025'], class: ['动作'], lang: ['国语'] },
  },
  {
    type_id: 2,
    type_name: '动作片',
    type_pid: 1,
    extend: null,
  },
  {
    type_id: 3,
    type_name: '剧集',
    type_pid: 0,
    extend: { area: ['中国'], year: ['2024'], class: ['悬疑'], lang: ['英语'] },
  },
];

describe('buildFilterRows', () => {
  it('keeps constant 5 filter rows plus order across root selections', () => {
    const rows = buildFilterRows(types, { by: 'hits', area: '中国' }, 1);
    expect(rows.map((row) => row.kind)).toEqual(['type', 'subtype', 'area', 'year', 'lang', 'order']);
    expect(rows.find((row) => row.kind === 'type')?.selected).toBe('1');
    expect(rows.find((row) => row.kind === 'subtype')?.options.map((o) => o.value)).toEqual(['1', '2', 'class:动作']);
    expect(rows.find((row) => row.kind === 'order')?.selected).toBe('hits');
  });

  it('keeps subtype row with hint when global option is selected', () => {
    const rows = buildFilterRows(types, {}, 0);
    expect(rows.map((row) => row.kind)).toEqual(['type', 'subtype', 'area', 'year', 'lang', 'order']);
    expect(rows.find((row) => row.kind === 'type')?.selected).toBe('0');
    expect(rows.find((row) => row.kind === 'subtype')?.emptyHint).toBeTruthy();
  });

  it('keeps the parent channel lit when a child type is selected', () => {
    const rows = buildFilterRows(types, {}, 2);
    expect(rows.find((row) => row.kind === 'type')?.selected).toBe('1');
    expect(rows.find((row) => row.kind === 'subtype')?.selected).toBe('2');
  });

  it('tracks class genre selection inside the subtype row', () => {
    const rows = buildFilterRows(types, { class: '动作' }, 1);
    expect(rows.find((row) => row.kind === 'subtype')?.selected).toBe('class:动作');
  });

  it('keeps constant 5 rows even when a category has no candidates', () => {
    const bare: VodType = { type_id: 10, type_name: '空分类', type_pid: 0, extend: null };
    const rows = buildFilterRows([bare], {}, 10);
    expect(rows.map((row) => row.kind)).toEqual(['type', 'subtype', 'area', 'year', 'lang', 'order']);
    expect(rows.find((row) => row.kind === 'area')?.options).toEqual([{ label: '全部', value: '' }]);
  });
});
