import { Fragment, useCallback, useState, type ReactNode } from 'react';
import type { Spotlight, VodItem } from '@/shared/api/types';
import { useStartup } from '@/shared/api/config';
import { FeedAdCard } from '@/shared/ads/FeedAdCard';
import { activeAd, adInterval, shouldInsertFeed } from '@/shared/ads/ad';
import { MediaCard } from '@/shared/ui/MediaCard';
import { PosterCard } from '@/shared/ui/PosterCard';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { ScrollRail } from './ScrollRail';
import { BlockPanoramicCard } from './BlockRail';
import type { SpotlightSlot } from './api';

const FALLBACK_TITLE: Record<SpotlightSlot, string> = {
  featured: '编辑精选',
  hot: '本周热播',
  guess: '猜你喜欢',
};

/** 只在后台没有给出副标题时补默认文案；后台配置始终优先。 */
const FALLBACK_SUBTITLE: Record<SpotlightSlot, string> = {
  featured: '这一周，值得留出时间',
  hot: '大家正在看',
  guess: '从你看过的片单里挑的',
};

/** 后端 spotlight 模块：热度榜复用全景流光卡片横滑，编辑精选横向两行，猜你喜欢竖版横滑。 */
export function SpotlightRail({ slot, data }: { slot: SpotlightSlot; data: Spotlight }) {
  const [brokenIds, setBrokenIds] = useState<number[]>([]);
  const feedAd = activeAd(useStartup().data?.ads?.sdk_informationflow);
  const feedEvery = feedAd ? adInterval(feedAd) : 0;

  const markBroken = useCallback((id: number) => {
    setBrokenIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
  }, []);

  const portrait = slot === 'guess';
  const isHot = slot === 'hot';
  const visible = data.vods.filter((vod) => {
    if (brokenIds.includes(vod.vod_id)) return false;
    return portrait ? Boolean(vod.vod_pic) : Boolean(vod.vod_pic_slide || vod.vod_pic);
  });
  if (visible.length === 0) return null;

  const withSlots = (card: (vod: VodItem, index: number) => ReactNode, variant: 'poster' | 'landscape') =>
    visible.map((vod, index) => (
      <Fragment key={`${vod.vod_id}-${index}`}>
        {card(vod, index)}
        {feedAd && shouldInsertFeed(index, feedEvery) ? <FeedAdCard ad={feedAd} variant={variant} /> : null}
      </Fragment>
    ));

  return (
    <section className="sf-section page-shell">
      <SectionHeader
        title={data.title || FALLBACK_TITLE[slot]}
        subtitle={data.subtitle || FALLBACK_SUBTITLE[slot]}
      />
      {isHot ? (
        <ScrollRail label={`${data.title || FALLBACK_TITLE[slot]}全景列表`}>
          {withSlots(
            (vod, index) => (
              <BlockPanoramicCard
                key={vod.vod_id}
                vod={vod}
                priority={index < 6}
                hideOnError
                onImageError={markBroken}
              />
            ),
            'landscape',
          )}
        </ScrollRail>
      ) : portrait ? (
        <ScrollRail label={`${data.title || FALLBACK_TITLE[slot]}横向列表`}>
          {withSlots(
            (vod, index) => (
              <PosterCard
                key={vod.vod_id}
                vod={vod}
                ratio="card"
                priority={index < 7}
                hideOnError
                onImageError={markBroken}
              />
            ),
            'poster',
          )}
        </ScrollRail>
      ) : (
        <ScrollRail label={`${data.title || FALLBACK_TITLE[slot]}横向两行列表`} layout="two-row">
          {withSlots(
            (vod, index) => (
              <MediaCard
                key={vod.vod_id}
                vod={vod}
                priority={index < 6}
                hideOnError
                onImageError={markBroken}
              />
            ),
            'landscape',
          )}
        </ScrollRail>
      )}
    </section>
  );
}
