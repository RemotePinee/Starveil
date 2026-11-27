import { ArrowUpRight } from '@phosphor-icons/react';
import type { AdSlot } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { useCoverImage } from '@/shared/lib/useCoverImage';
import { adHref } from './ad';

type Props = {
  ad: AdSlot;
  /** 与所在 rail 的卡片比例保持一致。 */
  variant?: 'poster' | 'landscape';
};

/** 信息流广告卡：后台 `sdk_informationflow` 的 Web 出口。 */
export function FeedAdCard({ ad, variant = 'poster' }: Props) {
  const { imgRef, showImage, onError, onLoad } = useCoverImage(ad.image || undefined);
  if (ad.image && !showImage) return null;
  const href = adHref(ad);
  const className = cn('sf-card sf-ad-card', variant === 'landscape' && 'is-landscape');

  const body = (
    <>
      <div className="sf-ad-card-media">
        {ad.image && showImage ? (
          <img
            ref={imgRef}
            src={ad.image}
            alt=""
            loading="lazy"
            decoding="async"
            onLoad={onLoad}
            onError={onError}
          />
        ) : (
          <span className="sf-ad-fallback" aria-hidden>
            广告
          </span>
        )}
        <span className="sf-ad-badge">广告</span>
      </div>
      <span className="sf-ad-card-title">{ad.title || '精选推荐'}</span>
      {ad.subtitle ? <span className="sf-ad-card-sub">{ad.subtitle}</span> : null}
      {href ? (
        <span className="sf-ad-card-cta">
          了解详情
          <ArrowUpRight className="size-3" aria-hidden />
        </span>
      ) : null}
    </>
  );

  return (
    <div className={className}>
      {href ? (
        <a
          href={href}
          className="sf-card-link"
          aria-label={ad.title || '广告'}
          target="_blank"
          rel="noopener noreferrer"
        >
          {body}
        </a>
      ) : (
        <div className="sf-card-link" aria-label={ad.title || '广告'}>
          {body}
        </div>
      )}
    </div>
  );
}
