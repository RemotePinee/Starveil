import { Link } from '@tanstack/react-router';
import { Star } from '@phosphor-icons/react';
import type { VodItem } from '@/shared/api/types';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';

function SideRelatedThumb({ src }: { src: string }) {
  const { imgRef, showImage, onError, onLoad } = useCoverImage(src);
  return (
    <div className="h-14 w-10 shrink-0 overflow-hidden rounded-control bg-raised">
      {showImage ? (
        <img
          ref={imgRef}
          src={src}
          alt=""
          loading="lazy"
          decoding="async"
          onLoad={onLoad}
          onError={onError}
          className={`size-full object-cover transition-transform duration-500 group-hover:scale-105 ${IMG_FADE_CLASS}`}
        />
      ) : null}
    </div>
  );
}

type Props = {
  vodId: number;
  relatedVods?: VodItem[];
  blurb?: string;
  score?: string;
  meta?: string[];
};

/**
 * 宽屏侧坞下半区补位：当影片集数较少（如电影/迷你剧 1~12 集）时，
 * 用紧凑相关推荐或影片速览自然承接剩余空间，消除右侧栏底部大片空黑。
 */
export function WatchSideRelated({ vodId, relatedVods, blurb, score, meta }: Props) {
  const picks = (relatedVods ?? [])
    .filter((item) => item.vod_id !== vodId && Boolean(item.vod_pic))
    .slice(0, 4);

  if (picks.length > 0) {
    return (
      <div className="mt-5 flex min-h-0 flex-1 flex-col rounded-card bg-raised/55 p-3">
        <div className="mb-2.5 flex shrink-0 items-center justify-between px-1">
          <h3 className="text-kicker font-medium text-secondary">接下来看</h3>
          <Link to="/filter" className="text-micro text-tertiary transition-colors hover:text-primary">
            片库 ↗
          </Link>
        </div>
        <div className="watch-ep-scroll watch-side-fade min-h-0 flex-1 space-y-1.5 pb-4">
          {picks.map((item) => {
            const itemScore = item.vod_score && Number(item.vod_score) > 0 ? item.vod_score : '';
            const sub = [item.vod_year, item.vod_area, item.vod_remarks].filter(Boolean).join(' · ');
            return (
              <Link
                key={item.vod_id}
                to="/detail/$vodId"
                params={{ vodId: String(item.vod_id) }}
                state={{
                  poster: item.vod_pic,
                  name: item.vod_name,
                  meta: [item.vod_year, item.vod_area, item.type_name, item.vod_remarks].filter(Boolean),
                  blurb: item.vod_blurb,
                }}
                className="group flex items-center gap-3 rounded-control p-1.5 transition-colors hover:bg-raised/80"
              >
                <SideRelatedThumb src={item.vod_pic} />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-kicker font-medium text-primary transition-colors group-hover:text-accent">
                    {item.vod_name}
                  </p>
                  {sub ? <p className="mt-0.5 truncate text-micro text-tertiary">{sub}</p> : null}
                  {itemScore ? (
                    <span className="mt-1 inline-flex items-center gap-1 font-mono text-micro text-gold">
                      <Star className="size-2.5" weight="fill" aria-hidden />
                      {itemScore}
                    </span>
                  ) : null}
                </div>
              </Link>
            );
          })}
        </div>
      </div>
    );
  }

  const cleanBlurb = blurb?.trim();
  const hasMeta = Boolean(meta?.length) || (Boolean(score) && Number(score) > 0);
  if (!cleanBlurb && !hasMeta) return null;

  return (
    <div className="mt-5 rounded-card bg-raised/55 p-3.5">
      <h3 className="text-kicker font-medium text-secondary">影片速览</h3>
      {hasMeta ? (
        <div className="mt-2 flex flex-wrap items-center gap-2 text-micro text-tertiary">
          {score && Number(score) > 0 ? (
            <span className="inline-flex items-center gap-1 font-mono text-gold">
              <Star className="size-3" weight="fill" aria-hidden />
              {score}
            </span>
          ) : null}
          {(meta ?? []).map((item) => (
            <span key={item}>{item}</span>
          ))}
        </div>
      ) : null}
      {cleanBlurb ? (
        <p className="mt-2.5 line-clamp-5 text-micro leading-5 text-secondary">{cleanBlurb}</p>
      ) : null}
    </div>
  );
}
