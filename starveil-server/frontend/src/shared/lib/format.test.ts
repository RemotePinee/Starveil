import { describe, expect, it } from 'vitest';
import {
  clampHeroDesc,
  compactCount,
  linkHref,
  safeExternalHref,
  safeFrameUrl,
  safeInternalPath,
  vodMeta,
} from './format';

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
    expect(linkHref({ target_type: 'vod', target_id: 7, url: 'https://example.com' })).toBe('/detail/7');
    expect(linkHref({ target_type: 'url', target_id: 0, url: 'https://example.com' })).toBe(
      'https://example.com',
    );
    expect(linkHref({ target_type: '', target_id: 0, url: '' })).toBe('#');
  });

  it('drops javascript and protocol-relative tricks from configured urls', () => {
    expect(linkHref({ target_type: 'url', target_id: 0, url: 'javascript:alert(1)' })).toBe('#');
    expect(linkHref({ target_type: 'url', target_id: 0, url: '/\\evil.example' })).toBe('#');
    expect(safeExternalHref('javascript:alert(1)')).toBe('');
    expect(safeExternalHref('data:text/html,<script>alert(1)</script>')).toBe('');
  });
});

describe('safeInternalPath', () => {
  it('accepts only same-origin absolute paths', () => {
    expect(safeInternalPath('/me')).toBe('/me');
    expect(safeInternalPath('/filter?type=1')).toBe('/filter?type=1');
    expect(safeInternalPath('//evil.example')).toBe('');
    expect(safeInternalPath('/\\evil.example')).toBe('');
    expect(safeInternalPath('javascript:alert(1)')).toBe('');
    expect(safeInternalPath('https://evil.example')).toBe('');
    expect(safeInternalPath(`/${'a'.repeat(400)}`)).toBe('');
  });
});

describe('safeFrameUrl', () => {
  it('allows https parse sites but rejects script and mixed-content urls', () => {
    expect(safeFrameUrl('https://jx.example.com/?url=https%3A%2F%2Fv.example.com%2F1.m3u8')).toBe(
      'https://jx.example.com/?url=https%3A%2F%2Fv.example.com%2F1.m3u8',
    );
    expect(safeFrameUrl('http://jx.example.com/')).toBe('');
    expect(safeFrameUrl('javascript:alert(1)')).toBe('');
    expect(safeFrameUrl('//jx.example.com/')).toBe('https://jx.example.com/');
  });
});

describe('clampHeroDesc', () => {
  it('keeps short copy intact and truncates second line before full width with ellipsis', () => {
    expect(clampHeroDesc('平凡少年韩立出生贫困')).toBe('平凡少年韩立出生贫困');
    const longText =
      '平凡少年韩立出生贫困，为了让家人过上更好的生活，自愿前去七玄门参加入门考核，最终经历磨难拜入墨大夫门下修炼长春功，并凭借掌天瓶步入漫漫修仙大道走向巅峰';
    const clamped = clampHeroDesc(longText);
    expect(clamped.endsWith('…')).toBe(true);
    expect(clamped.length).toBeLessThan(66);
    expect(clamped.length).toBeGreaterThan(55);
  });
});
