import { describe, expect, it } from 'vitest';
import { buildDetailHeroCandidates, resolveDetailHeroMedia } from './detailHeroModel';

describe('detailHeroModel', () => {
  it('orders candidates as backdrop -> banner -> poster and trims blanks', () => {
    const candidates = buildDetailHeroCandidates({
      vod_pic_slide: '  https://cdn.example.com/hz.jpg  ',
      vod_pic_banner: 'https://cdn.example.com/banner.jpg',
      vod_pic: 'https://cdn.example.com/vt.jpg',
    });

    expect(candidates).toEqual([
      { kind: 'backdrop', label: '横图', url: 'https://cdn.example.com/hz.jpg' },
      { kind: 'banner', label: '幻灯片图', url: 'https://cdn.example.com/banner.jpg' },
      { kind: 'poster', label: '竖图', url: 'https://cdn.example.com/vt.jpg' },
    ]);
  });

  it('deduplicates identical URLs while preserving highest-priority kind', () => {
    const candidates = buildDetailHeroCandidates({
      vod_pic_slide: 'https://cdn.example.com/same.jpg',
      vod_pic_banner: 'https://cdn.example.com/same.jpg',
      vod_pic: 'https://cdn.example.com/poster.jpg',
    });

    expect(candidates).toEqual([
      { kind: 'backdrop', label: '横图', url: 'https://cdn.example.com/same.jpg' },
      { kind: 'poster', label: '竖图', url: 'https://cdn.example.com/poster.jpg' },
    ]);
  });

  it('resolves empty, loading, ready, portrait fallback, and all-failed error states', () => {
    expect(resolveDetailHeroMedia([], 0, '')).toEqual({
      current: null,
      status: 'empty',
      isPortraitFallback: false,
      attemptedText: '',
    });

    const candidates = buildDetailHeroCandidates({
      vod_pic_slide: 'https://cdn.example.com/hz.jpg',
      vod_pic_banner: 'https://cdn.example.com/banner.jpg',
      vod_pic: 'https://cdn.example.com/vt.jpg',
    });

    expect(resolveDetailHeroMedia(candidates, 0, '')).toEqual({
      current: candidates[0],
      status: 'loading',
      isPortraitFallback: false,
      attemptedText: '横图 → 幻灯片图 → 竖图',
    });

    expect(resolveDetailHeroMedia(candidates, 0, 'https://cdn.example.com/hz.jpg')).toEqual({
      current: candidates[0],
      status: 'ready',
      isPortraitFallback: false,
      attemptedText: '横图 → 幻灯片图 → 竖图',
    });

    // 横图和幻灯片图失败后降级到竖图兜底
    expect(resolveDetailHeroMedia(candidates, 2, 'https://cdn.example.com/vt.jpg')).toEqual({
      current: candidates[2],
      status: 'ready',
      isPortraitFallback: true,
      attemptedText: '横图 → 幻灯片图 → 竖图',
    });

    // 所有候选均加载失败 -> 进入异常状态占位
    expect(resolveDetailHeroMedia(candidates, 3, '')).toEqual({
      current: null,
      status: 'error',
      isPortraitFallback: false,
      attemptedText: '横图 → 幻灯片图 → 竖图',
    });
  });
});
