import type { Spotlight } from '@/shared/api/types';
import { MediaCard } from '@/shared/ui/MediaCard';
import { PosterCard } from '@/shared/ui/PosterCard';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { ScrollRail } from './ScrollRail';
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

/** 后端 spotlight 模块：热度榜/编辑精选横向两行，猜你喜欢竖版横滑。 */
export function SpotlightRail({ slot, data }: { slot: SpotlightSlot; data: Spotlight }) {
  if (data.vods.length === 0) return null;
  const portrait = slot === 'guess';

  return (
    <section className="sf-section page-shell">
      <SectionHeader
        title={data.title || FALLBACK_TITLE[slot]}
        subtitle={data.subtitle || FALLBACK_SUBTITLE[slot]}
        to="/filter"
      />
      {portrait ? (
        <ScrollRail label={`${data.title || FALLBACK_TITLE[slot]}横向列表`}>
          {data.vods.map((vod, index) => (
            <PosterCard key={vod.vod_id} vod={vod} ratio="card" priority={index < 7} />
          ))}
        </ScrollRail>
      ) : (
        <ScrollRail label={`${data.title || FALLBACK_TITLE[slot]}横向两行列表`} layout="two-row">
          {data.vods.map((vod, index) => (
            <MediaCard key={vod.vod_id} vod={vod} priority={index < 6} />
          ))}
        </ScrollRail>
      )}
    </section>
  );
}
