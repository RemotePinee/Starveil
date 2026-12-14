import { describe, expect, it } from 'vitest';
import { parseSearchHistory } from './searchHistory';

describe('parseSearchHistory', () => {
  it('returns empty array on null or invalid JSON', () => {
    expect(parseSearchHistory(null)).toEqual([]);
    expect(parseSearchHistory('not-json')).toEqual([]);
    expect(parseSearchHistory('{}')).toEqual([]);
  });

  it('trims, deduplicates, truncates long terms, and caps at 8 items', () => {
    const raw = JSON.stringify([
      '  星际  ',
      '星际',
      '',
      42,
      'a'.repeat(80),
      '3',
      '4',
      '5',
      '6',
      '7',
      '8',
      '9',
    ]);
    const list = parseSearchHistory(raw);
    expect(list).toHaveLength(8);
    expect(list[0]).toBe('星际');
    expect(list[1]).toHaveLength(60);
    expect(list).not.toContain('9');
  });
});
