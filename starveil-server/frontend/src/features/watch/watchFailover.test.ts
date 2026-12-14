import { describe, expect, it } from 'vitest';
import type { PlayLine, PlaySource } from '@/shared/api/types';
import { findNextEpisode, pickNextPlayableLine, resolveEpisodeForSource } from './watchFailover';

const LINES: PlayLine[] = [
  { sid: 0, from: 'l1', url: 'https://a.example/1.m3u8', status: 'ready', current: true },
  { sid: 1, from: 'l2', url: 'https://b.example/1.m3u8', status: 'broken', current: false },
  { sid: 2, from: 'l3', url: 'https://c.example/1.m3u8', status: 'ready', current: false },
  { sid: 3, from: 'l4', url: '', status: 'ready', current: false },
];

const SOURCE: PlaySource = {
  sid: 0,
  from: 'l1',
  show: '线路一',
  need_parse: 0,
  has_player: false,
  parse_url: '',
  tip: '',
  url_count: 3,
  urls: [
    { nid: 1, name: '第1集', url: 'u1' },
    { nid: 2, name: '第2集', url: 'u2' },
    { nid: 3, name: '第3集', url: 'u3' },
  ],
};

describe('pickNextPlayableLine', () => {
  it('picks next ready line and skips broken, empty, current, and already-tried lines', () => {
    const tried = new Set<number>([0]);
    const picked = pickNextPlayableLine(LINES, 0, tried);
    expect(picked?.sid).toBe(2);

    tried.add(2);
    expect(pickNextPlayableLine(LINES, 2, tried)).toBeNull();
  });

  it('handles empty or undefined lines safely', () => {
    expect(pickNextPlayableLine(undefined, 0, new Set())).toBeNull();
    expect(pickNextPlayableLine([], 0, new Set())).toBeNull();
  });
});

describe('findNextEpisode', () => {
  it('returns following episode or null at end / unknown nid', () => {
    expect(findNextEpisode(SOURCE, 1)?.nid).toBe(2);
    expect(findNextEpisode(SOURCE, 3)).toBeNull();
    expect(findNextEpisode(SOURCE, 99)).toBeNull();
    expect(findNextEpisode(undefined, 1)).toBeNull();
  });
});

describe('resolveEpisodeForSource', () => {
  it('preserves matching nid or clamps to last available episode', () => {
    expect(resolveEpisodeForSource(SOURCE, 2)).toBe(2);
    expect(resolveEpisodeForSource(SOURCE, 10)).toBe(3);
  });
});
