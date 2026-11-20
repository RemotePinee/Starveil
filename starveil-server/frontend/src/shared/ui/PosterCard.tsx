import { useState } from 'react';
import { Play } from '@phosphor-icons/react';
import type { VodItem } from '@/shared/api/types';
import { compactCount, vodHref } from '@/shared/lib/format';
import { cn } from '@/shared/lib/cn';

type Props = {
  vod: VodItem;
  className?: string;
  showHits?: boolean;
  rank?: number;
};

/** 海报卡是 C 端的原子单位：首页横滑、搜索结果、榜单都用它。 */
export function PosterCard({ vod, className, showHits = false, rank }: Props) {
  const [broken, setBroken] = useState(false);
  const meta = [vod.vod_year, vod.vod_area].filter(Boolean).join(' · ');
  const showImage = Boolean(vod.vod_pic) && !broken;

  return (
    <a
      href={vodHref(vod.vod_id)}
      className={cn('group block w-poster-sm shrink-0 md:w-poster-lg', className)}
      aria-label={`${vod.vod_name}${meta ? `，${meta}` : ''}`}
    >
      <div className="relative aspect-2/3 overflow-hidden rounded-poster bg-gradient-to-br from-ink-700 via-ink-800 to-ink-950">
        <div className="grid size-full place-items-center">
          <span className="text-2xl font-semibold text-ink-500">{vod.vod_name.slice(0, 1)}</span>
        </div>

        {showImage ? (
          <img
            src={vod.vod_pic}
            alt=""
            loading="lazy"
            decoding="async"
            onError={() => setBroken(true)}
            className="absolute inset-0 size-full object-cover transition duration-500 group-hover:scale-105"
          />
        ) : null}

        <div className="absolute inset-0 bg-ink-950/0 transition group-hover:bg-ink-950/20" />
        <div className="poster-scrim absolute inset-x-0 bottom-0 px-2.5 pb-2.5 pt-10">
          <p className="line-clamp-1 text-body font-semibold text-onimage">{vod.vod_name}</p>
          <p className="mt-0.5 line-clamp-1 text-micro text-onimage-faint">{meta}</p>
        </div>

        {rank ? (
          <span className="absolute left-2 top-2 min-w-7 rounded-pill bg-scrim px-2 py-0.5 text-center text-micro font-semibold text-onimage">
            {rank}
          </span>
        ) : vod.vod_remarks ? (
          <span className="absolute left-2 top-2 rounded-pill bg-scrim px-2 py-0.5 text-micro text-onimage-soft">
            {vod.vod_remarks}
          </span>
        ) : null}

        {vod.vod_score && Number(vod.vod_score) > 0 ? (
          <span className="absolute right-2 top-2 rounded-pill bg-aqua px-2 py-0.5 text-micro font-semibold text-void">
            {vod.vod_score}
          </span>
        ) : null}

        <span className="absolute inset-0 grid place-items-center opacity-0 transition group-hover:opacity-100">
          <span className="grid size-10 place-items-center rounded-pill bg-glass text-onimage backdrop-blur">
            <Play weight="fill" className="size-4" aria-hidden />
          </span>
        </span>
      </div>

      {showHits && vod.vod_hits > 0 ? (
        <p className="mt-1.5 text-micro text-ink-300">{compactCount(vod.vod_hits)} 次播放</p>
      ) : null}
    </a>
  );
}
