import { useEffect, useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { DeviceMobile } from '@phosphor-icons/react';
import { useSiteName, useStartup } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import { PageHeader } from '@/shared/ui/PageHeader';
import { Pagination } from '@/shared/ui/Pagination';
import { AnimatedNumber } from '@/shared/ui/AnimatedNumber';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { useProgressiveCount } from '@/shared/lib/useProgressiveCount';
import { fetchVodPage } from '@/shared/api/vod';
import { ShortPlayCard } from './ShortPlayCard';

const PAGE_SIZE = 42;

export function ShortPlayPage() {
  const siteName = useSiteName();
  const startup = useStartup();
  const [selected, setSelected] = useState(0);
  const [page, setPage] = useState(1);

  useEffect(() => {
    document.title = `短剧 · ${siteName}`;
  }, [siteName]);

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
    queryKey: vodKeys.list({
      shortplay: configured ? typeIds || fallbackId : 'unconfigured',
      page,
      limit: PAGE_SIZE,
    }),
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) =>
      fetchVodPage(
        { type_ids: typeIds || undefined, type: typeIds ? undefined : fallbackId, page, limit: PAGE_SIZE },
        signal,
      ),
    enabled: configured,
    staleTime: 3 * 60 * 1000,
    retry: 1,
  });

  const listItems = query.data?.list ?? [];
  const visibleCount = useProgressiveCount(listItems.length, 21);
  const initialLoading = startup.isLoading || (configured && !query.data && query.isLoading);
  const updating = Boolean(query.data) && query.isFetching && query.isPlaceholderData;
  const total = query.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  const pickCategory = (next: number) => {
    if (next === selected) return;
    setSelected(next);
    setPage(1);
  };

  const goPage = (next: number) => {
    setPage(next);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <PageHeader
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
          {startup.isLoading ? (
            <div className="sf-listing-toolbar sf-skeleton-delay flex gap-2 overflow-hidden" aria-hidden>
              {[44, 76, 76, 76, 76].map((w, i) => (
                <span key={i} className={`sf-filter-chip sf-skeleton ${w > 60 ? 'w-22' : 'w-14'}`} />
              ))}
            </div>
          ) : types.length > 0 ? (
            <div className="sf-listing-toolbar sf-filter-options" role="tablist" aria-label="短剧分类">
              <button
                type="button"
                role="tab"
                aria-selected={selected === 0}
                onClick={() => pickCategory(0)}
                className={`sf-filter-chip${selected === 0 ? ' is-active' : ''}`}
              >
                全部
              </button>
              {types.map((item) => (
                <button
                  key={item.type_id}
                  type="button"
                  role="tab"
                  aria-selected={selected === item.type_id}
                  onClick={() => pickCategory(item.type_id)}
                  className={`sf-filter-chip${selected === item.type_id ? ' is-active' : ''}`}
                >
                  {item.type_name}
                </button>
              ))}
            </div>
          ) : null}

          {initialLoading ? (
            <>
              <div className="sf-result-bar sf-skeleton-delay" aria-hidden>
                <span className="sf-skeleton h-4 w-32 rounded-pill" />
              </div>
              <PosterGridSkeleton count={21} />
            </>
          ) : null}

          {startup.isSuccess && !configured ? (
            <EmptyState title="还没配置短剧分类" hint="在后台「基础」里填写短剧分类 ID 后，这里才会出片" compact />
          ) : null}
          {query.isError && !query.data ? (
            <ErrorState message="短剧加载失败" onRetry={() => void query.refetch()} />
          ) : null}
          {configured && query.data && query.data.list.length === 0 ? (
            <EmptyState title="还没有短剧" hint="运营正在补充内容" compact />
          ) : null}

          {query.data && query.data.list.length > 0 ? (
            <>
              <div className="sf-result-bar">
                <div className="sf-result-summary">
                  <span className="sf-result-count">
                    共 <AnimatedNumber value={total} format={(n) => n.toLocaleString('zh-CN')} /> 部短剧
                  </span>
                  {updating ? <span className="text-kicker text-tertiary">更新中…</span> : null}
                </div>
                {totalPages > 1 ? (
                  <span className="font-mono text-kicker text-tertiary">
                    <AnimatedNumber value={page} /> / {totalPages} 页
                  </span>
                ) : null}
              </div>
              <div className={`sf-poster-grid transition-opacity duration-150${updating ? ' opacity-60' : ''}`}>
                {listItems.slice(0, visibleCount).map((vod, index) => (
                  <ShortPlayCard key={vod.vod_id} vod={vod} priority={index < 14} />
                ))}
              </div>
              <Pagination page={page} totalPages={totalPages} onChange={goPage} />
            </>
          ) : null}
        </div>
      </div>
    </main>
  );
}
