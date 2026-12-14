import { useEffect } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useSiteName } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState, RankSkeleton } from '@/shared/ui/States';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';
import { useProgressiveCount } from '@/shared/lib/useProgressiveCount';
import { fetchRankCatalog } from './api';
import type { RankTab } from './searchParams';

const TABS = [
  { id: 'list' as const, label: '总榜' },
  { id: 'week' as const, label: '周榜' },
  { id: 'day' as const, label: '日榜' },
];

export function RankPage() {
  const siteName = useSiteName();
  const { tab = 'list' } = useSearch({ from: '/rank' });
  const navigate = useNavigate();
  const rank = useQuery({
    queryKey: vodKeys.rank(tab),
    // 来回切榜单时先挂着上一次的数据，避免整屏闪空
    placeholderData: keepPreviousData,
    queryFn: () => fetchRankCatalog(tab),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  useEffect(() => {
    document.title = `榜单 · ${siteName}`;
  }, [siteName]);

  const groups = rank.data?.list ?? [];
  const visibleGroups = useProgressiveCount(groups.length, 2);
  const { containerRef: tabsRef, indicatorRef: tabIndicatorRef } = useSlidingIndicator<HTMLDivElement>(tab);

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <header>
          <h1 className="sf-page-title">榜单</h1>
          <p className="mt-2 text-body text-secondary">热度来自真实播放，不按编辑口味排序。</p>
          <div className="mt-5 flex items-center gap-4">
            <div ref={tabsRef} className="sf-sort is-sliding" role="tablist" aria-label="榜单切换">
              <span ref={tabIndicatorRef} className="sf-sort-indicator" aria-hidden />
              {TABS.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  role="tab"
                  data-slide-key={item.id}
                  aria-selected={tab === item.id}
                  onClick={() => void navigate({ to: '/rank', search: { tab: item.id as RankTab } })}
                  className={tab === item.id ? 'is-active' : ''}
                >
                  {item.label}
                </button>
              ))}
            </div>
          </div>
        </header>

        {!rank.data && rank.isLoading ? <RankSkeleton /> : null}
        {rank.isError && !rank.data ? (
          <div className="mt-8">
            <ErrorState message="榜单加载失败" onRetry={() => void rank.refetch()} />
          </div>
        ) : null}
        {rank.data && groups.length === 0 ? (
          <div className="mt-8">
            <EmptyState title="这个榜单还没有内容" hint="换一个榜看看" compact />
          </div>
        ) : null}

        <div>
          {groups.slice(0, visibleGroups).map((group, groupIndex) => (
            <section
              key={group.vod_type_id}
              className={groupIndex >= 2 ? 'sf-section sf-deferred-section' : 'sf-section'}
            >
              <div className="sf-section-head">
                <h2 className="sf-section-title">{group.vod_type_name}</h2>
                <span className="text-micro text-tertiary">{group.vod_list.length} 部</span>
              </div>
              <div className="sf-poster-grid is-two-rows">
                {group.vod_list.slice(0, 14).map((vod, index) => (
                  <PosterCard
                    key={vod.vod_id}
                    vod={vod}
                    rank={index + 1}
                    priority={groupIndex === 0 && index < 7}
                    className="w-full"
                  />
                ))}
              </div>
            </section>
          ))}
        </div>
      </div>
    </main>
  );
}
