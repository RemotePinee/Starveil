import { describe, expect, it } from 'vitest';
import { buildPlayerStandby, formatClockTime, isDetailAutoplayEnabled } from './watchPlayback';

describe('isDetailAutoplayEnabled', () => {
  it('defaults to true when startup config is absent or empty (matching Android StartupMapper)', () => {
    expect(isDetailAutoplayEnabled(undefined)).toBe(true);
    expect(isDetailAutoplayEnabled(null)).toBe(true);
    expect(isDetailAutoplayEnabled({})).toBe(true);
    expect(isDetailAutoplayEnabled({ app_detail_autoplay: '' })).toBe(true);
    expect(isDetailAutoplayEnabled({ app_detail_autoplay: '   ' })).toBe(true);
  });

  it('returns true for enabled values and false for explicit disabled values', () => {
    expect(isDetailAutoplayEnabled({ app_detail_autoplay: '1' })).toBe(true);
    expect(isDetailAutoplayEnabled({ app_detail_autoplay: '0' })).toBe(false);
    expect(isDetailAutoplayEnabled({ app_detail_autoplay: ' 0 ' })).toBe(false);
    expect(isDetailAutoplayEnabled({ app_detail_autoplay: 'false' })).toBe(false);
  });
});

describe('formatClockTime', () => {
  it('formats seconds as MM:SS and H:MM:SS cleanly with safe bounds', () => {
    expect(formatClockTime(-5)).toBe('00:00');
    expect(formatClockTime(Number.NaN)).toBe('00:00');
    expect(formatClockTime(0)).toBe('00:00');
    expect(formatClockTime(65)).toBe('01:05');
    expect(formatClockTime(3665)).toBe('1:01:05');
  });
});

describe('buildPlayerStandby', () => {
  it('builds poster-free theater metadata with source, episode, and resume checkpoint', () => {
    const info = buildPlayerStandby({
      title: '  凡人修仙传  ',
      sourceLabel: '自建线路',
      episodeTitle: '第12集',
      year: '2026',
      area: '内地',
      resumeSec: 185,
    });

    expect(info).toEqual({
      title: '凡人修仙传',
      kicker: '自建线路 · 第12集',
      meta: ['2026', '内地'],
      resumeLabel: '03:05',
    });
  });

  it('uses clean fallbacks and omits resumeLabel under 1 second', () => {
    const info = buildPlayerStandby({
      title: '',
      resumeSec: 0.4,
    });

    expect(info).toEqual({
      title: '待播影片',
      kicker: '正片就绪',
      meta: [],
      resumeLabel: undefined,
    });
  });
});
