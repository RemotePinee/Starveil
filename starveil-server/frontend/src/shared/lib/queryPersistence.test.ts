import { describe, expect, it } from 'vitest';
import { selectSnapshotEntries } from './queryPersistence';

describe('selectSnapshotEntries', () => {
  it('filters non-persistable prefixes and keeps newest vod entries within cap', () => {
    const entries = selectSnapshotEntries(
      [
        { key: ['header-search', 'abc'], data: { list: [] }, updatedAt: 500 },
        { key: ['home', 'banners'], data: { list: [1] }, updatedAt: 100 },
        { key: ['vod', 'list', 1], data: { n: 1 }, updatedAt: 10 },
        { key: ['vod', 'list', 2], data: { n: 2 }, updatedAt: 30 },
        { key: ['vod', 'list', 3], data: { n: 3 }, updatedAt: 20 },
      ],
      { maxVod: 2 },
    );

    expect(entries.map((item) => item.key)).toEqual([
      ['home', 'banners'],
      ['vod', 'list', 2],
      ['vod', 'list', 3],
    ]);
  });

  it('skips entries that exceed maxChars budget', () => {
    const entries = selectSnapshotEntries(
      [
        { key: ['config', 'site'], data: { name: 'ok' }, updatedAt: 200 },
        { key: ['home', 'blocks'], data: { big: 'x'.repeat(500) }, updatedAt: 100 },
      ],
      { maxChars: 120 },
    );

    expect(entries).toHaveLength(1);
    expect(entries[0]?.key).toEqual(['config', 'site']);
  });
});
