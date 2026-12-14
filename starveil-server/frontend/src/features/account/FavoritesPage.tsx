import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { ArrowLeft, Trash } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import type { Favorite } from '@/shared/api/types';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { AuthGate } from '@/shared/auth/AuthGate';
import { PageHeader } from '@/shared/ui/PageHeader';
import { Pagination } from '@/shared/ui/Pagination';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';
import { fetchFavorites, removeFavorites } from './api';

const PAGE_SIZE = 24;

function FavoriteCard({ item, onRemove }: { item: Favorite; onRemove: () => void }) {
  const { imgRef, showImage, onError, onLoad } = useCoverImage(item.poster);
  const linkState = { poster: item.poster, name: item.title };
  return (
    <div className="group relative min-w-0">
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(item.vod_id) }}
        state={linkState}
        className="block"
      >
        <div className="relative aspect-2/3 overflow-hidden rounded-poster bg-raised">
          {showImage ? (
            <img
              ref={imgRef}
              src={item.poster}
              alt=""
              loading="lazy"
              decoding="async"
              onLoad={onLoad}
              onError={onError}
              className={`size-full object-cover transition-transform duration-700 group-hover:scale-[1.04] ${IMG_FADE_CLASS}`}
            />
          ) : (
            <div className="grid size-full place-items-center bg-[linear-gradient(155deg,var(--color-overlay),var(--color-sunken))] font-display text-hero text-primary/10">
              {item.title.slice(0, 1)}
            </div>
          )}
          <div className="absolute inset-0 bg-canvas/0 transition-colors group-hover:bg-canvas/18" />
        </div>
      </Link>
      <button
        type="button"
        onClick={onRemove}
        aria-label={`取消收藏 ${item.title}`}
        className="absolute right-2.5 top-2.5 grid size-8 place-items-center rounded-pill bg-scrim text-onimage opacity-0 backdrop-blur transition-opacity group-hover:opacity-100 focus:opacity-100"
      >
        <Trash className="size-3.5" aria-hidden />
      </button>
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(item.vod_id) }}
        state={linkState}
        className="mt-3 block"
      >
        <p className="line-clamp-1 text-body font-medium text-primary transition-colors group-hover:text-accent">
          {item.title}
        </p>
        <p className="mt-1 line-clamp-1 text-micro text-tertiary">已收藏</p>
      </Link>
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
      <main className="screen-pad">
        <div className="page-shell">
          <Link
            to="/me"
            className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            个人中心
          </Link>
          <PageHeader
            title="我的收藏"
            lead="想再看一遍的片，都留在这里。"
            actions={
              query.data ? (
                <span className="rounded-pill bg-surface px-4 py-2.5 font-mono text-micro text-secondary">
                  {query.data.total} 部影片
                </span>
              ) : null
            }
          />

          <div className="mt-10">
            {query.isError ? (
              <ErrorState message="收藏加载失败" onRetry={() => void query.refetch()} />
            ) : null}
            {query.isLoading && !query.data ? <PosterGridSkeleton /> : null}
            {query.data && query.data.list.length === 0 ? (
              <EmptyState title="还没有收藏" hint="在影片详情页点收藏，就会出现在这里" />
            ) : null}
            {query.data && query.data.list.length > 0 ? (
              <>
                <div className="grid grid-cols-2 gap-x-gutter gap-y-9 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
                  {query.data.list.map((item) => (
                    <FavoriteCard key={item.vod_id} item={item} onRemove={() => remove.mutate([item.vod_id])} />
                  ))}
                </div>
                <Pagination page={page} totalPages={totalPages} onChange={setPage} />
              </>
            ) : null}
          </div>
        </div>
      </main>
    </AuthGate>
  );
}
