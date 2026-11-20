import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { Play, TrendUp } from '@phosphor-icons/react';
import type { Banner } from '@/shared/api/types';
import { vodHref } from '@/shared/lib/format';

const FALLBACK_TITLE = '今晚，看点好的';

export function Hero({ banner }: { banner: Banner }) {
  const [broken, setBroken] = useState(false);
  const target = banner.vod_id > 0 ? vodHref(banner.vod_id) : banner.url || '#';
  const title = banner.title || FALLBACK_TITLE;
  const showImage = Boolean(banner.pic) && !broken;

  return (
    <section className="relative isolate min-h-128 overflow-hidden md:min-h-144">
      <div className="absolute inset-0 -z-20 bg-gradient-to-br from-ink-700 via-ink-900 to-void" />
      {showImage ? (
        <img
          src={banner.pic}
          alt=""
          onError={() => setBroken(true)}
          className="absolute inset-0 -z-20 size-full object-cover"
          fetchPriority="high"
        />
      ) : null}
      <div className="hero-scrim absolute inset-0 -z-10" />
      <div className="hero-scrim-x absolute inset-0 -z-10" />

      <div className="mx-auto flex min-h-128 w-full max-w-7xl flex-col justify-end px-page pb-12 pt-32 md:min-h-144 md:pb-16">
        <p className="mb-3 inline-flex w-fit items-center gap-2 rounded-pill border border-ink-600/70 bg-scrim px-3 py-1 text-micro tracking-[0.18em] text-aqua-soft">
          <span className="size-1.5 rounded-pill bg-aqua" aria-hidden />
          STARVEIL 今日推荐
        </p>

        <h1 className="max-w-3xl text-balance text-4xl font-semibold leading-[1.05] tracking-tight text-onimage sm:text-5xl md:text-6xl">
          {title}
        </h1>

        <p className="mt-4 line-clamp-2 max-w-xl text-body leading-6 text-onimage-soft md:text-base">
          {banner.subtitle || '一部好片，留给今晚。'}
        </p>

        <div className="mt-7 flex flex-wrap items-center gap-3">
          <a
            href={target}
            className="inline-flex items-center gap-2 rounded-pill bg-aqua px-6 py-3 text-body font-semibold text-void transition hover:bg-aqua-soft"
          >
            <Play weight="fill" className="size-4" aria-hidden />
            立即观看
          </a>
          <Link
            to="/rank"
            className="inline-flex items-center gap-2 rounded-pill border border-onimage/30 bg-glass px-6 py-3 text-body text-onimage backdrop-blur transition hover:border-onimage/60"
          >
            <TrendUp className="size-4" aria-hidden />
            看榜单
          </Link>
        </div>
      </div>
    </section>
  );
}
