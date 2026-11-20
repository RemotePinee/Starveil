import { describe, expect, it } from 'vitest';
import { compactCount, linkHref, vodMeta } from './format';

describe('compactCount', () => {
  it('turns large play counts into Chinese units', () => {
    expect(compactCount(0)).toBe('');
    expect(compactCount(-1)).toBe('');
    expect(compactCount(9999)).toBe('9999');
    expect(compactCount(15_000)).toBe('1.5万');
    expect(compactCount(100_000_000)).toBe('1.0亿');
  });
});

describe('vodMeta', () => {
  it('drops empty fields instead of leaving separators', () => {
    expect(vodMeta({ vod_year: '2025', vod_area: '中国', vod_remarks: '全40集' })).toBe(
      '2025 · 中国 · 全40集',
    );
    expect(vodMeta({ vod_year: '2025', vod_area: '', vod_remarks: '' })).toBe('2025');
  });
});

describe('linkHref', () => {
  it('prefers internal vod links and falls back to the configured url', () => {
    expect(linkHref({ target_type: 'vod', target_id: 7, url: 'https://example.com' })).toBe('/vod/7');
    expect(linkHref({ target_type: 'url', target_id: 0, url: 'https://example.com' })).toBe(
      'https://example.com',
    );
    expect(linkHref({ target_type: '', target_id: 0, url: '' })).toBe('#');
  });
});
