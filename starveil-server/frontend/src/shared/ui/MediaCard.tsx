import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { VodItem } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { useCardPress } from '@/shared/lib/useCardPress';
import { useCoverImage } from '@/shared/lib/useCoverImage';
import { CoverFallback } from './CoverFallback';

type Props = {
  vod: VodItem;
  className?: string;
  priority?: boolean;
  /** 首页横排卡片在横图与竖图均失效时直接隐藏整张卡片，避免露出占位框。 */
  hideOnError?: boolean;
  onImageError?: (vodId: number) => void;
};

/**
 * 参考站影片卡：16:9 画框 + 底部状态 + 右侧评分 + 卡下标题。
 * 3D 阻尼倾斜与光斑由 useCardTilt 驱动，触屏不启用。
 */
export function MediaCard({ vod, className, priority = false, hideOnError = false, onImageError }: Props) {
  const [hidden, setHidden] = useState(false);
  const { innerRef, tiltProps } = useCardTilt();
  const { cardRef, pressProps } = useCardPress();
  const { imgRef, cover, showImage, onError, onLoad } = useCoverImage(vod.vod_pic_slide, vod.vod_pic, () => {
    if (hideOnError) setHidden(true);
    onImageError?.(vod.vod_id);
  });

  if (hideOnError && (hidden || (!vod.vod_pic_slide && !vod.vod_pic))) return null;

  const score = vod.vod_score && Number(vod.vod_score) > 0 ? vod.vod_score : '';

  return (
    <div ref={cardRef} {...pressProps} className={cn('sf-card', className)}>
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(vod.vod_id) }}
        className="sf-card-link"
        aria-label={vod.vod_name}
        title={vod.vod_name}
        {...tiltProps}
      >
        <div ref={innerRef} className="sf-card-inner">
          <div className="sf-card-media">
            {showImage ? (
              <img
                ref={imgRef}
                src={cover}
                alt=""
                loading={priority ? 'eager' : 'lazy'}
                fetchPriority={priority ? 'high' : 'auto'}
                decoding="async"
                onLoad={onLoad}
                onError={onError}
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
      </Link>
    </div>
  );
}
