import { useEffect } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { Crown } from '@phosphor-icons/react';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState, RailSkeleton } from '@/shared/ui/States';
import { fetchRankCatalog } from './api';
import type { RankTab } from './searchParams';

const TABS: Array<{ id: RankTab; label: string }> = [
  { id: 'zhui', label: '追更榜' },
  { id: 'list', label: '总榜' },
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

  return (
    <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
      <header>
        <p className="inline-flex items-center gap-2 text-kicker tracking-[0.18em] text-gold">
          <Crown weight="fill" className="size-4" aria-hidden />
          RANKING
        </p>
        <h1 className="mt-2 text-3xl font-semibold tracking-tight text-ink-50 md:text-4xl">Starveil 榜单</h1>
        <p className="mt-2 text-kicker text-ink-300">热度来自真实播放，不按编辑口味排序。</p>
      </header>

      <div className="mt-7 flex gap-2" role="tablist" aria-label="榜单类型">
        {TABS.map((item) => (
          <button
            key={item.id}
            type="button"
            role="tab"
            aria-selected={tab === item.id}
            onClick={() => void navigate({ to: '/rank', search: { tab: item.id } })}
            className={
              tab === item.id
                ? 'rounded-pill bg-selected px-5 py-2 text-kicker font-semibold text-on-selected'
                : 'rounded-pill border border-ink-600 px-5 py-2 text-kicker text-ink-100 transition hover:border-aqua'
            }
          >
            {item.label}
          </button>
        ))}
      </div>

      {rank.isLoading ? (
        <div className="mt-10">
          <RailSkeleton count={6} />
        </div>
      ) : null}
      {rank.isError ? (
        <div className="mt-10">
          <ErrorState message="榜单加载失败" onRetry={() => void rank.refetch()} />
        </div>
      ) : null}
      {rank.data && groups.length === 0 ? (
        <div className="mt-10">
          <EmptyState title="这个榜单还没有内容" hint="换一个榜看看" />
        </div>
      ) : null}

      <div className="mt-10 flex flex-col gap-rail">
        {groups.map((group) => (
          <section key={group.vod_type_id}>
            <div className="mb-4 flex items-baseline gap-3">
              <h2 className="text-title font-semibold text-ink-50">{group.vod_type_name}</h2>
              <span className="text-micro text-ink-500">{group.vod_list.length} 部</span>
            </div>
            <div className="no-scrollbar -mx-page flex gap-gutter overflow-x-auto px-page pb-2">
              {group.vod_list.slice(0, 12).map((vod, index) => (
                <PosterCard key={vod.vod_id} vod={vod} rank={index + 1} showHits />
              ))}
            </div>
          </section>
        ))}
      </div>
    </main>
  );
}
