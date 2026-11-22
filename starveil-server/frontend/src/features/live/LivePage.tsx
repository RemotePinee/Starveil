import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Broadcast, ArrowUpRight } from '@phosphor-icons/react';
import { PageHeader } from '@/shared/ui/PageHeader';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { safeExternalHref } from '@/shared/lib/format';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import { fetchLive } from '@/shared/api/community';

export function LivePage() {
  const [group, setGroup] = useState('');
  const query = useQuery({
    queryKey: ['live', group],
    queryFn: () => fetchLive(group),
    staleTime: 60 * 1000,
    retry: 1,
  });
  const groups = query.data?.groups ?? [];
  const showSkeleton = useDelayedLoading(query.isLoading);

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <PageHeader
          eyebrow="Live"
          title="直播"
          lead="按频道分类浏览，点击频道在新窗口打开。"
          actions={
            <span className="inline-flex items-center gap-2 text-kicker text-secondary">
              <span className="relative flex size-2">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-danger opacity-60" />
                <span className="relative inline-flex size-2 rounded-full bg-danger" />
              </span>
              正在直播
            </span>
          }
        />

        <div className="sf-listing">
        {groups.length > 0 ? (
          <div className="sf-listing-toolbar flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => setGroup('')}
              className={`sf-filter-chip${group === '' ? ' is-active' : ''}`}
            >
              全部
            </button>
            {groups.map((item) => (
              <button
                key={item.group || 'all'}
                type="button"
                onClick={() => setGroup(item.group)}
                className={`sf-filter-chip${group === item.group ? ' is-active' : ''}`}
              >
                {item.group || '未分组'}
                <span className="ml-2 text-micro opacity-60">{item.count}</span>
              </button>
            ))}
          </div>
        ) : null}

        {query.isError ? (
          <div>
            <ErrorState message="直播加载失败" onRetry={() => void query.refetch()} />
          </div>
        ) : null}
        {showSkeleton ? (
          <div>
            <PosterGridSkeleton count={12} />
          </div>
        ) : null}
        {query.data && query.data.list.length === 0 ? (
          <div>
            <EmptyState title="当前分组没有频道" hint="换一个分组看看" compact />
          </div>
        ) : null}

        {query.data && query.data.list.length > 0 ? (
          <div className="grid grid-cols-2 gap-x-gutter gap-y-8 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
            {query.data.list.map((channel) => {
              const href = safeExternalHref(channel.url);
              return (
              <a
                key={channel.id}
                href={href || '#'}
                target={href ? '_blank' : undefined}
                rel="noopener noreferrer"
                className="group block min-w-0"
              >
                <div className="relative aspect-video overflow-hidden rounded-poster bg-raised">
                  {channel.img ? (
                    <img
                      src={channel.img}
                      alt=""
                      loading="lazy"
                      className="size-full object-cover transition-transform duration-700 group-hover:scale-[1.04]"
                    />
                  ) : (
                    <div className="absolute inset-0 grid place-items-center bg-[radial-gradient(circle_at_70%_20%,var(--color-accent-soft),transparent_58%),linear-gradient(140deg,var(--color-overlay),var(--color-sunken))]">
                      <Broadcast className="size-8 text-tertiary" aria-hidden />
                    </div>
                  )}
                  <div className="absolute inset-0 bg-canvas/0 transition-colors group-hover:bg-canvas/22" />
                  <span className="absolute left-3 top-3 inline-flex items-center gap-1.5 rounded-pill bg-danger px-2.5 py-1 text-micro font-semibold text-onimage">
                    <span className="size-1.5 rounded-pill bg-onimage" aria-hidden />
                    LIVE
                  </span>
                  <ArrowUpRight className="absolute right-3 top-3 size-4 text-onimage opacity-0 transition-opacity group-hover:opacity-100" aria-hidden />
                </div>
                <p className="mt-3 line-clamp-1 text-body font-medium text-primary transition-colors group-hover:text-accent">
                  {channel.name}
                </p>
                <p className="mt-1 line-clamp-1 text-micro text-tertiary">{channel.group || '未分组'}</p>
              </a>
              );
            })}
          </div>
        ) : null}
        </div>
      </div>
    </main>
  );
}
