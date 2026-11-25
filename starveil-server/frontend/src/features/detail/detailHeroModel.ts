import type { VodDetail } from '@/shared/api/types';

export type HeroImageKind = 'backdrop' | 'banner' | 'poster';

export type HeroImageCandidate = {
  kind: HeroImageKind;
  label: string;
  url: string;
};

export type HeroMediaStatus = 'ready' | 'loading' | 'empty' | 'error';

export const HERO_KIND_LABEL: Record<HeroImageKind, string> = {
  backdrop: '横图',
  banner: '幻灯片图',
  poster: '竖图',
};

/**
 * 详情页头图候选链：横图 -> 幻灯片图 -> 竖图兜底。
 *
 * 按优先级去重，避免多字段指向同一失效 URL 时反复触发 onError。
 */
export function buildDetailHeroCandidates(
  source: Pick<VodDetail, 'vod_pic_slide' | 'vod_pic_banner' | 'vod_pic'>,
): HeroImageCandidate[] {
  const raw: Array<{ kind: HeroImageKind; url?: string }> = [
    { kind: 'backdrop', url: source.vod_pic_slide },
    { kind: 'banner', url: source.vod_pic_banner },
    { kind: 'poster', url: source.vod_pic },
  ];
  const seen = new Set<string>();
  const candidates: HeroImageCandidate[] = [];

  for (const entry of raw) {
    const url = entry.url?.trim() ?? '';
    if (!url || seen.has(url)) continue;
    seen.add(url);
    candidates.push({
      kind: entry.kind,
      label: HERO_KIND_LABEL[entry.kind],
      url,
    });
  }
  return candidates;
}

export type HeroMediaView = {
  current: HeroImageCandidate | null;
  status: HeroMediaStatus;
  isPortraitFallback: boolean;
  attemptedText: string;
};

/** 根据当前失败次数与已加载 URL 计算头图展示状态。 */
export function resolveDetailHeroMedia(
  candidates: HeroImageCandidate[],
  failedCount: number,
  loadedUrl: string,
): HeroMediaView {
  const attemptedText = candidates.map((item) => item.label).join(' → ');
  if (candidates.length === 0) {
    return { current: null, status: 'empty', isPortraitFallback: false, attemptedText };
  }
  const current = candidates[failedCount] ?? null;
  if (!current) {
    return { current: null, status: 'error', isPortraitFallback: false, attemptedText };
  }
  return {
    current,
    status: loadedUrl === current.url ? 'ready' : 'loading',
    isPortraitFallback: current.kind === 'poster',
    attemptedText,
  };
}
