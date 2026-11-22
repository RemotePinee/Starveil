import { useState } from 'react';
import type { VodItem } from '@/shared/api/types';
import { vodHref } from '@/shared/lib/format';
import { cn } from '@/shared/lib/cn';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { useCardPress } from '@/shared/lib/useCardPress';
import { CoverFallback } from './CoverFallback';

type Props = {
  vod: VodItem;
  className?: string;
  priority?: boolean;
};

/**
 * 参考站影片卡：16:9 画框 + 底部状态 + 右侧评分 + 卡下标题。
 * 3D 阻尼倾斜与光斑由 useCardTilt 驱动，触屏不启用。
 */
export function MediaCard({ vod, className, priority = false }: Props) {
  const [broken, setBroken] = useState(false);
  const { innerRef, tiltProps } = useCardTilt();
  const { cardRef, pressProps } = useCardPress();
  const showImage = Boolean(vod.vod_pic) && !broken;
  const score = vod.vod_score && Number(vod.vod_score) > 0 ? vod.vod_score : '';

  return (
    <div ref={cardRef} {...pressProps} className={cn('sf-card', className)}>
      <a
        href={vodHref(vod.vod_id)}
        className="sf-card-link"
        aria-label={vod.vod_name}
        title={vod.vod_name}
        {...tiltProps}
      >
        <div ref={innerRef} className="sf-card-inner">
          <div className="sf-card-media">
            {showImage ? (
              <img
                src={vod.vod_pic}
                alt=""
                loading={priority ? 'eager' : 'lazy'}
                fetchPriority={priority ? 'high' : 'auto'}
                decoding="async"
                onError={() => setBroken(true)}
                className="sf-card-img"
              />
            ) : (
              <CoverFallback />
            )}
            <span className="sf-card-shade" aria-hidden />
            {score ? <span className="sf-card-score">{score}</span> : null}
            {vod.vod_remarks ? <span className="sf-card-remarks">{vod.vod_remarks}</span> : null}
          </div>
        </div>
        <span className="sf-card-title">{vod.vod_name}</span>
      </a>
    </div>
  );
}
