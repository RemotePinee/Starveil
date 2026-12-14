import { describe, expect, it } from 'vitest';
import { danmakuSignature, isFatalPlayerError, isHlsUrl, shouldRestoreHiddenTime } from './types';

describe('isHlsUrl', () => {
  it('recognizes standard, uppercase, query, and parameter HLS streams', () => {
    expect(isHlsUrl('https://cdn.example.com/live/index.m3u8')).toBe(true);
    expect(isHlsUrl('https://cdn.example.com/live/INDEX.M3U8?token=abc')).toBe(true);
    expect(isHlsUrl('/api/v1.vod/stream?format=m3u8&id=1')).toBe(true);
    expect(isHlsUrl('https://cdn.example.com/a.m3u8#t=10')).toBe(true);
  });

  it('rejects empty strings and non-HLS direct files', () => {
    expect(isHlsUrl('')).toBe(false);
    expect(isHlsUrl('https://cdn.example.com/video.mp4')).toBe(false);
    expect(isHlsUrl('https://cdn.example.com/video.m3u8.mp4')).toBe(false);
  });
});

describe('danmakuSignature', () => {
  it('produces stable signatures for equivalent lists and changes when content mutates', () => {
    expect(danmakuSignature([])).toBe('0');
    const a = [{ text: 'hello', time: 1.5, mode: 0 as const }];
    const b = [{ text: 'hello', time: 1.5, mode: 0 as const }];
    const c = [...a, { text: 'world', time: 2, mode: 1 as const }];
    expect(danmakuSignature(a)).toBe(danmakuSignature(b));
    expect(danmakuSignature(a)).not.toBe(danmakuSignature(c));
  });
});

describe('isFatalPlayerError', () => {
  it('ignores non-fatal HLS segment errors when media element has no error', () => {
    expect(isFatalPlayerError({ fatal: false }, false)).toBe(false);
    expect(isFatalPlayerError({ originError: { fatal: false } }, false)).toBe(false);
  });

  it('treats fatal, mediaError, or unknown errors as fatal', () => {
    expect(isFatalPlayerError({ fatal: false }, true)).toBe(true);
    expect(isFatalPlayerError({ fatal: true }, false)).toBe(true);
    expect(isFatalPlayerError({ mediaError: { code: 3 } }, false)).toBe(true);
    expect(isFatalPlayerError(undefined, false)).toBe(true);
  });
});

describe('shouldRestoreHiddenTime', () => {
  it('restores only when returning near 0 after real playback progress', () => {
    expect(shouldRestoreHiddenTime(42, 0)).toBe(true);
    expect(shouldRestoreHiddenTime(18, 0.5)).toBe(true);
    expect(shouldRestoreHiddenTime(42, Number.NaN)).toBe(true);
    expect(shouldRestoreHiddenTime(42, 44)).toBe(false);
    expect(shouldRestoreHiddenTime(2, 0)).toBe(false);
  });
});
