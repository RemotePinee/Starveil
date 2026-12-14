import { memo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { VodItem } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { useCardPress } from '@/shared/lib/useCardPress';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';
import { CoverFallback } from '@/shared/ui/CoverFallback';

type Props = {
  vod: VodItem;
  priority?: boolean;
  className?: string;
  hideOnError?: boolean;
  onImageError?: (vodId: number) => void;
};

/** 竖版短剧卡：列表页与短剧展示页「更多短剧」共用，点击携带基础摘要供首帧无闪烁铺底。 */
export const ShortPlayCard = memo(function ShortPlayCard({
  vod,
  priority = false,
  className,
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
        to="/shortplay/$vodId"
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
          <div className="relative aspect-2/3 overflow-hidden rounded-poster bg-raised">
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
            {score ? <span className="sf-card-score">{score}</span> : null}
            {vod.vod_remarks ? <span className="sf-card-remarks">{vod.vod_remarks}</span> : null}
          </div>
        </div>
        <span className="sf-card-title">{vod.vod_name}</span>
      </Link>
    </div>
  );
});
