import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { ArrowLeft, Trash } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import type { Favorite } from '@/shared/api/types';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { AuthGate } from '@/shared/auth/AuthGate';
import { fetchFavorites, removeFavorites } from './api';

const PAGE_SIZE = 24;

function FavoriteCard({ item, onRemove }: { item: Favorite; onRemove: () => void }) {
  return (
    <div className="group relative">
      <a href={`/vod/${item.vod_id}`} className="block">
        <div className="relative aspect-2/3 overflow-hidden rounded-poster bg-ink-800">
          {item.poster ? (
            <img src={item.poster} alt="" loading="lazy" className="size-full object-cover" />
          ) : (
            <div className="grid size-full place-items-center text-2xl font-semibold text-ink-500">
              {item.title.slice(0, 1)}
            </div>
          )}
          <div className="poster-scrim absolute inset-x-0 bottom-0 px-2.5 pb-2.5 pt-10">
            <p className="line-clamp-1 text-body font-semibold text-onimage">{item.title}</p>
          </div>
        </div>
      </a>
      <button
        type="button"
        onClick={onRemove}
        aria-label={`取消收藏 ${item.title}`}
        className="absolute right-2 top-2 grid size-8 place-items-center rounded-pill bg-scrim text-onimage opacity-0 transition group-hover:opacity-100 focus:opacity-100"
      >
        <Trash className="size-4" aria-hidden />
      </button>
    </div>
  );
}

export function FavoritesPage() {
  const [page, setPage] = useState(1);
  const queryClient = useQueryClient();
  const session = useSession();
  const query = useQuery({
    queryKey: ['account', 'favorites', page],
    queryFn: () => fetchFavorites(page, PAGE_SIZE),
    enabled: Boolean(session.data),
    staleTime: 30 * 1000,
    retry: 1,
  });
  const remove = useMutation({
    mutationFn: (ids: number[]) => removeFavorites(ids),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['account', 'favorites'] }),
  });

  const totalPages = Math.max(1, Math.ceil((query.data?.total ?? 0) / PAGE_SIZE));

  return (
    <AuthGate title="登录后查看收藏" hint="收藏跟账号绑定，换设备也能找到。">
      <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <div className="mt-3 flex items-end justify-between gap-4">
          <div>
            <p className="text-kicker tracking-[0.18em] text-aqua">FAVORITES</p>
            <h1 className="mt-2 text-3xl font-semibold text-ink-50">我的收藏</h1>
          </div>
          {query.data ? <p className="text-kicker text-ink-300">共 {query.data.total} 部</p> : null}
        </div>

        {query.isError ? (
          <div className="mt-8"><ErrorState message="收藏加载失败" onRetry={() => void query.refetch()} /></div>
        ) : null}
        {query.data && query.data.list.length === 0 ? (
          <div className="mt-8"><EmptyState title="还没有收藏" hint="在影片详情页点收藏，就会出现在这里" /></div>
        ) : null}

        {query.data && query.data.list.length > 0 ? (
          <>
            <div className="mt-7 grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
              {query.data.list.map((item) => (
                <FavoriteCard key={item.vod_id} item={item} onRemove={() => remove.mutate([item.vod_id])} />
              ))}
            </div>
            {totalPages > 1 ? (
              <nav className="mt-10 flex items-center justify-center gap-3" aria-label="分页">
                <button type="button" disabled={page <= 1} onClick={() => setPage(page - 1)} className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 disabled:opacity-40">上一页</button>
                <span className="text-kicker text-ink-300">{page} / {totalPages}</span>
                <button type="button" disabled={page >= totalPages} onClick={() => setPage(page + 1)} className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 disabled:opacity-40">下一页</button>
              </nav>
            ) : null}
          </>
        ) : null}
      </main>
    </AuthGate>
  );
}
