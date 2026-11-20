import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Broadcast } from '@phosphor-icons/react';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { cn } from '@/shared/lib/cn';
import { fetchLive } from './api';

export function LivePage() {
  const [group, setGroup] = useState('');
  const query = useQuery({
    queryKey: ['live', group],
    queryFn: () => fetchLive(group),
    staleTime: 60 * 1000,
    retry: 1,
  });
  const groups = query.data?.groups ?? [];

  return (
    <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
      <p className="inline-flex items-center gap-2 text-kicker tracking-[0.18em] text-coral">
        <Broadcast className="size-4" aria-hidden />
        LIVE
      </p>
      <h1 className="mt-2 text-3xl font-semibold tracking-tight text-ink-50 md:text-4xl">直播</h1>
      <p className="mt-2 text-kicker text-ink-300">按频道分类浏览，点击频道在新窗口打开。</p>

      {groups.length > 0 ? (
        <div className="no-scrollbar mt-6 flex gap-2 overflow-x-auto pb-1">
          <button
            type="button"
            onClick={() => setGroup('')}
            className={cn('shrink-0 rounded-pill px-4 py-2 text-kicker transition', group === '' ? 'bg-selected font-semibold text-on-selected' : 'border border-ink-600 text-ink-100')}
          >
            全部
          </button>
          {groups.map((item) => (
            <button
              key={item.group || 'all'}
              type="button"
              onClick={() => setGroup(item.group)}
              className={cn('shrink-0 rounded-pill px-4 py-2 text-kicker transition', group === item.group ? 'bg-selected font-semibold text-on-selected' : 'border border-ink-600 text-ink-100')}
            >
              {item.group || '未分组'} <span className="text-ink-500">{item.count}</span>
            </button>
          ))}
        </div>
      ) : null}

      {query.isError ? <div className="mt-8"><ErrorState message="直播加载失败" onRetry={() => void query.refetch()} /></div> : null}
      {query.data && query.data.list.length === 0 ? <div className="mt-8"><EmptyState title="当前分组没有频道" hint="换一个分组看看" /></div> : null}

      <div className="mt-8 grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
        {(query.data?.list ?? []).map((channel) => (
          <a
            key={channel.id}
            href={channel.url || '#'}
            target={channel.url ? '_blank' : undefined}
            rel="noopener noreferrer"
            className="group overflow-hidden rounded-card border border-ink-700 bg-ink-900/40 transition hover:border-aqua/60"
          >
            <div className="relative aspect-video overflow-hidden bg-gradient-to-br from-ink-700 to-void">
              <div className="grid size-full place-items-center text-2xl font-semibold text-ink-500/60">
                {channel.name.slice(0, 1)}
              </div>
              {channel.img ? <img src={channel.img} alt="" loading="lazy" className="absolute inset-0 size-full object-cover transition duration-500 group-hover:scale-105" /> : null}
              <span className="absolute left-2 top-2 inline-flex items-center gap-1 rounded-pill bg-coral px-2 py-0.5 text-micro font-semibold text-void">
                <span className="size-1.5 rounded-pill bg-void" aria-hidden />
                LIVE
              </span>
            </div>
            <div className="p-3">
              <p className="line-clamp-1 text-body font-medium text-ink-50">{channel.name}</p>
              <p className="mt-0.5 text-micro text-ink-300">{channel.group || '未分组'}</p>
            </div>
          </a>
        ))}
      </div>
    </main>
  );
}
