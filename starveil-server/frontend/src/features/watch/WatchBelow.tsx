import { useQuery } from '@tanstack/react-query';
import type { VodItem } from '@/shared/api/types';
import { fetchVodPage } from '@/shared/api/vod';
import { CommentsPanel } from './CommentsPanel';
import { RelatedRail } from './WatchInfo';

type Props = {
  vodId: number;
  typeId: number | undefined;
  relatedVods?: VodItem[];
  showRelated: boolean;
  showComments: boolean;
};

/** 播放页下半屏：相关推荐与评论区，两个块都受后台详情页开关控制。 */
export function WatchBelow({ vodId, typeId, relatedVods, showRelated, showComments }: Props) {
  const hasServerRelated = Boolean(relatedVods && relatedVods.length > 0);
  const fallback = useQuery({
    queryKey: ['watch', 'related', typeId],
    queryFn: () => fetchVodPage({ type: typeId, page: 1, limit: 20 }),
    enabled: Boolean(typeId) && showRelated && !hasServerRelated,
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  const list = hasServerRelated ? (relatedVods ?? []) : (fallback.data?.list ?? []);

  return (
    <>
      {showRelated ? <RelatedRail vodId={vodId} related={list} /> : null}
      {showComments ? (
        <section id="comments" className="mt-10">
          <CommentsPanel vodId={vodId} embedded />
        </section>
      ) : null}
    </>
  );
}
