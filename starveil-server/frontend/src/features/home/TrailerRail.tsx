import type { VodItem } from '@/shared/api/types';
import { MediaCard } from '@/shared/ui/MediaCard';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { ScrollRail } from './ScrollRail';

/**
 * 新片预告：运营在后台配一个「预告分类」，采集进来的预告片只在这一行露面。
 *
 * 不给「更多」入口——那个分类被服务端从分类树里隐藏了（见 handlers/vod.go 的
 * types 上那段 skip 判断），点进去只会落到空列表。要看得在这一行里横向翻。
 *
 * 卡片复用 MediaCard（16:9 横版），与「编辑精选」同一套版式：预告片是横屏素材，
 * 用竖版海报卡会把人脸裁掉一半。
 */
export function TrailerRail({ items }: { items: VodItem[] }) {
  if (items.length === 0) return null;
  return (
    <section className="sf-section page-shell">
      <SectionHeader title="新片预告" subtitle="还没上映的新片，先看一支" />
      <ScrollRail label="新片预告">
        {items.map((vod) => (
          <MediaCard key={vod.vod_id} vod={vod} />
        ))}
      </ScrollRail>
    </section>
  );
}
