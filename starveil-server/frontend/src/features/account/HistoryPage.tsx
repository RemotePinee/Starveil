import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { ArrowLeft, Clock } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import type { Progress } from '@/shared/api/types';
import { EmptyState, ErrorState, RailSkeleton } from '@/shared/ui/States';
import { AuthGate } from '@/shared/auth/AuthGate';
import { PageHeader } from '@/shared/ui/PageHeader';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';
import { fetchHistory } from '@/shared/api/community';

function watched(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '刚开播';
  const minutes = Math.floor(seconds / 60);
  return minutes > 0 ? `已看 ${minutes} 分钟` : '已看不足 1 分钟';
}

function updated(ts: number): string {
  if (!Number.isFinite(ts) || ts <= 0) return '';
  return new Date(ts * 1000).toLocaleDateString('zh-CN');
}

function HistoryRow({ item }: { item: Progress }) {
  const { imgRef, showImage, onError, onLoad } = useCoverImage(item.vod_pic);
  return (
    <Link
      to="/detail/$vodId"
      params={{ vodId: String(item.vod_id) }}
      state={{ poster: item.vod_pic, name: item.vod_name }}
      className="group flex items-center gap-4 rounded-card p-2.5 transition-colors duration-200 hover:bg-surface sm:gap-5"
    >
      <div className="relative aspect-2/3 w-16 shrink-0 overflow-hidden rounded-card bg-raised sm:w-20">
        {showImage ? (
          <img
            ref={imgRef}
            src={item.vod_pic}
            alt=""
            loading="lazy"
            decoding="async"
            onLoad={onLoad}
            onError={onError}
            className={`size-full object-cover ${IMG_FADE_CLASS}`}
          />
        ) : (
          <span className="grid size-full place-items-center font-display text-title text-tertiary">
            {item.vod_name.slice(0, 1)}
          </span>
        )}
      </div>
      <div className="min-w-0 flex-1">
        <p className="truncate text-body font-medium text-primary transition-colors group-hover:text-accent">
          {item.vod_name}
        </p>
        <p className="mt-1 truncate text-micro text-tertiary">
          {[item.type_name, item.vod_class].filter(Boolean).join(' · ') || '继续观看'}
        </p>
        <p className="mt-2 inline-flex items-center gap-1.5 text-micro text-accent">
          <Clock className="size-3" aria-hidden />
          {watched(item.progress_sec)}
        </p>
      </div>
      <span className="hidden shrink-0 text-micro text-tertiary sm:inline">{updated(item.updated_at)}</span>
    </Link>
  );
}

export function HistoryPage() {
  const session = useSession();
  const query = useQuery({
    queryKey: ['account', 'history'],
    queryFn: fetchHistory,
    enabled: Boolean(session.data),
    staleTime: 30 * 1000,
    retry: 1,
  });

  return (
    <AuthGate title="登录后查看历史" hint="最近看过的 10 部影片会出现在这里。">
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <Link
            to="/me"
            className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            个人中心
          </Link>
          <PageHeader
            title="观看历史"
            lead="从上次停下的地方继续。"
            actions={
              query.data ? (
                <span className="rounded-pill bg-surface px-4 py-2.5 font-mono text-micro text-secondary">
                  {query.data.list.length} 条记录
                </span>
              ) : null
            }
          />

          <div className="mt-10">
            {query.isError ? <ErrorState message="历史加载失败" onRetry={() => void query.refetch()} /> : null}
            {query.isLoading && !query.data ? <RailSkeleton count={4} /> : null}
            {query.data && query.data.list.length === 0 ? (
              <EmptyState title="还没有观看记录" hint="看过一集后，这里会自动留下进度" />
            ) : null}
            {query.data && query.data.list.length > 0 ? (
              <div className="flex flex-col gap-1">
                {query.data.list.map((item) => (
                  <HistoryRow key={item.vod_id} item={item} />
                ))}
              </div>
            ) : null}
          </div>
        </div>
      </main>
    </AuthGate>
  );
}
