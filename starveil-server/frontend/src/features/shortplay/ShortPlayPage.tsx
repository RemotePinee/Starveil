import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { DeviceMobile } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import type { VodItem } from '@/shared/api/types';
import { PageHeader } from '@/shared/ui/PageHeader';
import { CoverFallback } from '@/shared/ui/CoverFallback';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import { fetchVodPage } from '@/shared/api/vod';

const PAGE_SIZE = 48;

function ShortPlayCard({ vod }: { vod: VodItem }) {
  const [broken, setBroken] = useState(false);
  const { innerRef, tiltProps } = useCardTilt();
  const score = vod.vod_score && Number(vod.vod_score) > 0 ? vod.vod_score : '';

  return (
    <div className="sf-card">
      <Link to="/shortplay/$vodId" params={{ vodId: String(vod.vod_id) }} className="sf-card-link" {...tiltProps}>
        <div ref={innerRef} className="sf-card-inner">
          <div className="relative aspect-2/3 overflow-hidden rounded-poster bg-raised">
            {vod.vod_pic && !broken ? (
              <img src={vod.vod_pic} alt="" loading="lazy" onError={() => setBroken(true)} className="sf-card-img" />
            ) : (
              <CoverFallback />
            )}
            <span className="sf-card-shade" aria-hidden />
            {score ? <span className="sf-card-score">{score}</span> : null}
            {vod.vod_remarks ? <span className="sf-card-remarks">{vod.vod_remarks}</span> : null}
          </div>
        </div>
        <span className="sf-card-title">{vod.vod_name}</span>
      </Link>
    </div>
  );
}

export function ShortPlayPage() {
  const startup = useStartup();
  const [selected, setSelected] = useState(0);
  const types = startup.data?.shortplay_types ?? [];
  const fallbackId = startup.data?.shortplay_type_id ?? 0;
  const categoryIds = (startup.data?.shortplay_categories ?? []).flatMap((item) => [
    item.id,
    ...(item.children ?? []).map((child) => child.id),
  ]);
  const configured = types.length > 0 || fallbackId > 0 || categoryIds.length > 0;
  const typeIds =
    selected > 0
      ? String(selected)
      : types.length > 0
        ? types.map((item) => item.type_id).join(',')
        : categoryIds.join(',');
  const query = useQuery({
    queryKey: vodKeys.list({ shortplay: configured ? typeIds || fallbackId : 'unconfigured', page: 1, limit: PAGE_SIZE }),
    queryFn: ({ signal }) =>
      fetchVodPage(
        { type_ids: typeIds || undefined, type: typeIds ? undefined : fallbackId, page: 1, limit: PAGE_SIZE },
        signal,
      ),
    enabled: configured,
    staleTime: 3 * 60 * 1000,
    retry: 1,
  });
  const showSkeleton = useDelayedLoading(startup.isLoading || (configured && query.isLoading));

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <PageHeader
          eyebrow="Short play"
          title="短剧"
          lead="竖屏节奏，一集接一集。"
          actions={
            <span className="inline-flex items-center gap-2 text-kicker text-secondary">
              <DeviceMobile className="size-4" aria-hidden />
              竖屏播放
            </span>
          }
        />

        <div className="sf-listing">
        {types.length > 0 ? (
          <div className="sf-listing-toolbar flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => setSelected(0)}
              className={`sf-filter-chip${selected === 0 ? ' is-active' : ''}`}
            >
              全部
            </button>
            {types.map((item) => (
              <button
                key={item.type_id}
                type="button"
                onClick={() => setSelected(item.type_id)}
                className={`sf-filter-chip${selected === item.type_id ? ' is-active' : ''}`}
              >
                {item.type_name}
              </button>
            ))}
          </div>
        ) : null}

        <div>
          {showSkeleton ? <PosterGridSkeleton count={12} /> : null}
          {startup.isSuccess && !configured ? (
            <EmptyState title="还没配置短剧分类" hint="在后台「基础」里填写短剧分类 ID 后，这里才会出片" compact />
          ) : null}
          {query.isError ? <ErrorState message="短剧加载失败" onRetry={() => void query.refetch()} /> : null}
          {configured && query.data && query.data.list.length === 0 ? (
            <EmptyState title="还没有短剧" hint="运营正在补充内容" compact />
          ) : null}
          {query.data && query.data.list.length > 0 ? (
            <div className="sf-poster-grid">
              {query.data.list.map((vod) => (
                <ShortPlayCard key={vod.vod_id} vod={vod} />
              ))}
            </div>
          ) : null}
        </div>
        </div>
      </div>
    </main>
  );
}
