import { Fragment, type ReactNode } from 'react';
import type { HomeBlock, VodItem } from '@/shared/api/types';
import { useStartup } from '@/shared/api/config';
import { FeedAdCard } from '@/shared/ads/FeedAdCard';
import { activeAd, adInterval, shouldInsertFeed } from '@/shared/ads/ad';
import { MediaCard } from '@/shared/ui/MediaCard';
import { PosterCard } from '@/shared/ui/PosterCard';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { ScrollRail } from './ScrollRail';

/**
 * 首页栏目：由后台 block.layout 决定画框。
 * - land/hori/wide：16:9 固定两行横向翻页；
 * - grid2 / grid3：竖版海报网格；
 * - row（默认）：与热度榜相同的竖版横滑 rail，卡片尺寸一致。
 */
export function BlockRail({ block }: { block: HomeBlock }) {
  const feedAd = activeAd(useStartup().data?.ads?.sdk_informationflow);
  const feedEvery = feedAd ? adInterval(feedAd) : 0;
  if (block.vods.length === 0) return null;
  const landscape = /land|hori|wide/i.test(block.layout);
  const gridColumns = block.layout === 'grid2' ? 2 : block.layout === 'grid3' ? 3 : 0;
  const withSlots = (card: (vod: VodItem, index: number) => ReactNode, variant: 'poster' | 'landscape') =>
    block.vods.map((vod, index) => (
      <Fragment key={`${vod.vod_id}-${index}`}>
        {card(vod, index)}
        {feedAd && shouldInsertFeed(index, feedEvery) ? <FeedAdCard ad={feedAd} variant={variant} /> : null}
      </Fragment>
    ));

  return (
    <section className="sf-section page-shell">
      <SectionHeader title={block.title} subtitle={block.subtitle} to="/filter" />
      {landscape ? (
        <ScrollRail label={`${block.title}横向两行列表`} layout="two-row">
          {withSlots((vod, index) => (
            <MediaCard key={vod.vod_id} vod={vod} priority={index < 5} />
          ), 'landscape')}
        </ScrollRail>
      ) : gridColumns > 0 ? (
        <div className={`sf-poster-grid is-${gridColumns === 2 ? 'two' : 'three'}`}>
          {withSlots((vod, index) => (
            <PosterCard key={vod.vod_id} vod={vod} ratio="card" priority={index < 7} className="w-full" />
          ), 'poster')}
        </div>
      ) : (
        <ScrollRail label={`${block.title}横向列表`}>
          {withSlots((vod, index) => (
            <PosterCard key={vod.vod_id} vod={vod} ratio="card" priority={index < 7} />
          ), 'poster')}
        </ScrollRail>
      )}
    </section>
  );
}
