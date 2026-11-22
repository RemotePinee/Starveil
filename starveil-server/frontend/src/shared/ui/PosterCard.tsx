import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { VodItem } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { useCardPress } from '@/shared/lib/useCardPress';
import { CoverFallback } from './CoverFallback';

type Props = {
  vod: VodItem;
  className?: string;
  showHits?: boolean;
  rank?: number;
  priority?: boolean;
  ratio?: 'poster' | 'card';
};

/** 竖版海报卡：短剧、收藏与需要 2:3 画框的页面。 */
export function PosterCard({ vod, className, rank, priority = false, ratio = 'poster' }: Props) {
  const [broken, setBroken] = useState(false);
  const { innerRef, tiltProps } = useCardTilt();
  const { cardRef, pressProps } = useCardPress();
  const showImage = Boolean(vod.vod_pic) && !broken;
  const score = vod.vod_score && Number(vod.vod_score) > 0 ? vod.vod_score : '';

  return (
    <div ref={cardRef} {...pressProps} className={cn('sf-card min-w-0', className)}>
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(vod.vod_id) }}
        className="sf-card-link"
        aria-label={vod.vod_name}
        {...tiltProps}
      >
        <div ref={innerRef} className="sf-card-inner">
          <div className={cn('relative overflow-hidden rounded-poster bg-raised', ratio === 'card' ? 'aspect-3/4' : 'aspect-2/3')}>
            {showImage ? (
              <img
                src={vod.vod_pic}
                alt=""
                loading={priority ? 'eager' : 'lazy'}
                decoding="async"
                onError={() => setBroken(true)}
                className="sf-card-img"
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
}
