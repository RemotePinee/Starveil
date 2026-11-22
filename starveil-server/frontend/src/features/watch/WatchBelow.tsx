import { useQuery } from '@tanstack/react-query';
import { fetchVodPage } from '@/shared/api/vod';
import { CommentsPanel } from './CommentsPanel';
import { RelatedRail } from './WatchInfo';

type Props = {
  vodId: number;
  typeId: number | undefined;
  showRelated: boolean;
  showComments: boolean;
};

/** 播放页下半屏：相关推荐与评论区，两个块都受后台详情页开关控制。 */
export function WatchBelow({ vodId, typeId, showRelated, showComments }: Props) {
  const related = useQuery({
    queryKey: ['watch', 'related', typeId],
    queryFn: () => fetchVodPage({ type: typeId, page: 1, limit: 12 }),
    enabled: Boolean(typeId) && showRelated,
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  return (
    <>
      {showRelated ? <RelatedRail vodId={vodId} related={related.data?.list ?? []} /> : null}
      {showComments ? (
        <section id="comments" className="mt-10">
          <CommentsPanel vodId={vodId} embedded />
        </section>
      ) : null}
    </>
  );
}
