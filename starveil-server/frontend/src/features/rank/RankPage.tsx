import { useEffect } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';
import { fetchRankCatalog } from './api';
import type { RankTab } from './searchParams';

const TABS = [
  { id: 'zhui' as const, label: '追更榜' },
  { id: 'list' as const, label: '总榜' },
];

export function RankPage() {
  const { tab = 'zhui' } = useSearch({ from: '/rank' });
  const navigate = useNavigate();
  const rank = useQuery({
    queryKey: vodKeys.rank(),
    queryFn: fetchRankCatalog,
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  useEffect(() => {
    document.title = '榜单 · Starveil';
  }, []);

  const groups = rank.data?.[tab] ?? [];
  const showSkeleton = useDelayedLoading(rank.isLoading);
  const { containerRef: tabsRef, indicatorRef: tabIndicatorRef } = useSlidingIndicator<HTMLDivElement>(tab);

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <header>
          <h1 className="sf-page-title">榜单</h1>
          <p className="mt-2 text-body text-secondary">热度来自真实播放，不按编辑口味排序。</p>
          <div ref={tabsRef} className="sf-sort is-sliding mt-5" role="tablist" aria-label="榜单切换">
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
        </header>

        {showSkeleton ? (
          <div className="sf-poster-grid" aria-hidden>
            {Array.from({ length: 14 }, (_, index) => (
              <div key={index}>
                <div className="aspect-2/3 animate-pulse rounded-poster bg-raised" />
                <div className="mt-2 h-3 w-3/4 animate-pulse rounded-pill bg-raised" />
              </div>
            ))}
          </div>
        ) : null}
        {rank.isError ? <ErrorState message="榜单加载失败" onRetry={() => void rank.refetch()} /> : null}
        {rank.data && groups.length === 0 ? <div className="mt-8"><EmptyState title="这个榜单还没有内容" hint="换一个榜看看" compact /></div> : null}

        {groups.map((group) => (
          <section key={group.vod_type_id} className="sf-section">
            <div className="sf-section-head">
              <h2 className="sf-section-title">{group.vod_type_name}</h2>
              <span className="text-micro text-tertiary">{group.vod_list.length} 部</span>
            </div>
            <div className="sf-poster-grid">
              {group.vod_list.slice(0, 14).map((vod, index) => (
                <PosterCard key={vod.vod_id} vod={vod} rank={index + 1} className="w-full" />
              ))}
            </div>
          </section>
        ))}
      </div>
    </main>
  );
}
