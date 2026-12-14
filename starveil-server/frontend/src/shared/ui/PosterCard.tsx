import { memo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { VodItem } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { useCardPress } from '@/shared/lib/useCardPress';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';
import { CoverFallback } from './CoverFallback';

type Props = {
  vod: VodItem;
  className?: string;
  showHits?: boolean;
  rank?: number;
  priority?: boolean;
  ratio?: 'poster' | 'card';
  /** 首页与精选推荐在封面失效时直接整卡隐藏，不暴露占位灰块。 */
  hideOnError?: boolean;
  onImageError?: (vodId: number) => void;
};

/**
 * 竖版海报卡：短剧、收藏与需要 2:3 画框的页面。
 * 卡片 → 详情页时携带基础摘要，让详情 hero 首帧无白屏跳动。
 */
declare module '@tanstack/react-router' {
  interface HistoryState {
    poster?: string;
    name?: string;
    meta?: string[];
    blurb?: string;
  }
}

export const PosterCard = memo(function PosterCard({
  vod,
  className,
  rank,
  priority = false,
  ratio = 'poster',
  hideOnError = false,
  onImageError,
}: Props) {
  const [hidden, setHidden] = useState(false);
  const { innerRef, tiltProps } = useCardTilt();
  const { cardRef, pressProps } = useCardPress();
  const { imgRef, showImage, onError, onLoad } = useCoverImage(vod.vod_pic, undefined, () => {
    if (hideOnError) setHidden(true);
    onImageError?.(vod.vod_id);
  });

  if (hideOnError && (hidden || !vod.vod_pic)) return null;

  const score = vod.vod_score && Number(vod.vod_score) > 0 ? vod.vod_score : '';

  return (
    <div ref={cardRef} {...pressProps} className={cn('sf-card min-w-0', className)}>
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(vod.vod_id) }}
        state={{
          poster: vod.vod_pic,
          name: vod.vod_name,
          meta: [vod.vod_year, vod.vod_area, vod.type_name, vod.vod_remarks].filter(Boolean),
          blurb: vod.vod_blurb,
        }}
        className="sf-card-link"
        aria-label={vod.vod_name}
        {...tiltProps}
      >
        <div ref={innerRef} className="sf-card-inner">
          <div className={cn('relative overflow-hidden rounded-poster bg-raised', ratio === 'card' ? 'aspect-3/4' : 'aspect-2/3')}>
            {showImage ? (
              <img
                ref={imgRef}
                src={vod.vod_pic}
                alt=""
                loading={priority ? 'eager' : 'lazy'}
                decoding="async"
                onLoad={onLoad}
                onError={onError}
                className={`sf-card-img ${IMG_FADE_CLASS}`}
              />
            ) : (
              <CoverFallback />
            )}
            <span className="sf-card-shade" aria-hidden />
            {rank ? <span className="sf-card-score is-rank">第{rank}</span> : null}
            {score ? <span className="sf-card-score">{score}</span> : null}
            {vod.vod_remarks ? <span className="sf-card-remarks">{vod.vod_remarks}</span> : null}
          </div>
        </div>
        <span className="sf-card-title">{vod.vod_name}</span>
      </Link>
    </div>
  );
});
