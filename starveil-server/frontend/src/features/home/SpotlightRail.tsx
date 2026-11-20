import { useState } from 'react';
import { ArrowRight, Play } from '@phosphor-icons/react';
import type { Spotlight, VodItem } from '@/shared/api/types';
import { vodHref } from '@/shared/lib/format';
import { PosterCard } from '@/shared/ui/PosterCard';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import type { SpotlightSlot } from './api';

const FALLBACK: Record<SpotlightSlot, { title: string; subtitle: string }> = {
  featured: { title: '编辑精选', subtitle: '这一周，值得留出时间' },
  hot: { title: '本周热播', subtitle: '大家正在看' },
  guess: { title: '猜你喜欢', subtitle: '从你看过的片单里挑的' },
};

function FeatureCard({ vod }: { vod: VodItem }) {
  const [broken, setBroken] = useState(false);
  const showImage = Boolean(vod.vod_pic) && !broken;

  return (
    <a
      href={vodHref(vod.vod_id)}
      className="group relative isolate flex min-h-80 flex-col justify-end overflow-hidden rounded-card border border-ink-700 bg-gradient-to-br from-ink-700 via-ink-800 to-void p-6"
    >
      {showImage ? (
        <img
          src={vod.vod_pic}
          alt=""
          loading="lazy"
          onError={() => setBroken(true)}
          className="absolute inset-0 -z-20 size-full object-cover opacity-80 transition duration-700 group-hover:scale-105"
        />
      ) : null}
      <div className="absolute inset-0 -z-10 bg-gradient-to-t from-void via-void/45 to-transparent" />
      <span className="mb-3 inline-flex w-fit items-center gap-1.5 rounded-pill bg-glass px-2.5 py-1 text-micro text-onimage backdrop-blur">
        <Play weight="fill" className="size-3" aria-hidden />
        编辑推荐
      </span>
      <h3 className="text-2xl font-semibold tracking-tight text-onimage">{vod.vod_name}</h3>
      <p className="mt-1 line-clamp-2 max-w-md text-kicker leading-5 text-onimage-soft">{vod.vod_blurb}</p>
      <span className="mt-5 inline-flex items-center gap-1 text-kicker text-aqua-soft">
        查看详情 <ArrowRight className="size-3.5" aria-hidden />
      </span>
    </a>
  );
}

function FeaturedSpotlight({ data }: { data: Spotlight }) {
  const [lead, ...rest] = data.vods;
  if (!lead) return null;
  return (
    <div className="grid gap-gutter lg:grid-cols-[1.2fr_1fr]">
      <FeatureCard vod={lead} />
      <div className="grid grid-cols-2 gap-gutter sm:grid-cols-4 lg:grid-cols-2">
        {rest.slice(0, 4).map((vod) => (
          <PosterCard key={vod.vod_id} vod={vod} className="w-full md:w-full" />
        ))}
      </div>
    </div>
  );
}

export function SpotlightRail({ slot, data }: { slot: SpotlightSlot; data: Spotlight }) {
  if (data.vods.length === 0) return null;
  const fallback = FALLBACK[slot];
  return (
    <section className="mx-auto w-full max-w-7xl px-page">
      <SectionHeader
        title={data.title || fallback.title}
        subtitle={data.subtitle || fallback.subtitle}
        to="/search"
      />
      {slot === 'featured' ? (
        <FeaturedSpotlight data={data} />
      ) : (
        <div className="no-scrollbar -mx-page flex gap-gutter overflow-x-auto px-page pb-2">
          {data.vods.map((vod) => (
            <PosterCard key={vod.vod_id} vod={vod} />
          ))}
        </div>
      )}
    </section>
  );
}
