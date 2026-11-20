import type { HomeBlock } from '@/shared/api/types';
import { PosterCard } from '@/shared/ui/PosterCard';
import { SectionHeader } from '@/shared/ui/SectionHeader';

export function BlockRail({ block }: { block: HomeBlock }) {
  if (block.vods.length === 0) return null;
  return (
    <section className="mx-auto w-full max-w-7xl px-page">
      <SectionHeader title={block.title} subtitle={block.subtitle} to="/filter" />
      <div className="no-scrollbar -mx-page flex gap-gutter overflow-x-auto px-page pb-2">
        {block.vods.map((vod) => (
          <PosterCard key={vod.vod_id} vod={vod} />
        ))}
      </div>
    </section>
  );
}
