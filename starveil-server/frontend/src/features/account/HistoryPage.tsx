import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { ArrowLeft, Clock } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import type { Progress } from '@/shared/api/types';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { AuthGate } from '@/shared/auth/AuthGate';
import { fetchHistory } from './api';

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
  return (
    <a
      href={`/vod/${item.vod_id}`}
      className="group flex items-center gap-4 rounded-card border border-ink-700 bg-ink-900/40 p-3 transition hover:border-aqua/50"
    >
      <div className="relative aspect-2/3 w-16 shrink-0 overflow-hidden rounded-poster bg-ink-800">
        {item.vod_pic ? (
          <img src={item.vod_pic} alt="" loading="lazy" className="size-full object-cover" />
        ) : (
          <span className="grid size-full place-items-center text-lg font-semibold text-ink-500">
            {item.vod_name.slice(0, 1)}
          </span>
        )}
      </div>
      <div className="min-w-0 flex-1">
        <p className="truncate text-body font-semibold text-ink-50">{item.vod_name}</p>
        <p className="mt-1 truncate text-micro text-ink-300">
          {[item.type_name, item.vod_class].filter(Boolean).join(' · ') || '继续观看'}
        </p>
        <p className="mt-1 inline-flex items-center gap-1 text-micro text-aqua">
          <Clock className="size-3" aria-hidden />
          {watched(item.progress_sec)}
        </p>
      </div>
      <span className="shrink-0 text-micro text-ink-500">{updated(item.updated_at)}</span>
    </a>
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
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <div className="mt-3">
          <p className="text-kicker tracking-[0.18em] text-aqua">HISTORY</p>
          <h1 className="mt-2 text-3xl font-semibold text-ink-50">观看历史</h1>
        </div>

        {query.isError ? (
          <div className="mt-8"><ErrorState message="历史加载失败" onRetry={() => void query.refetch()} /></div>
        ) : null}
        {query.data && query.data.list.length === 0 ? (
          <div className="mt-8"><EmptyState title="还没有观看记录" hint="看过一集后，这里会自动留下进度" /></div>
        ) : null}

        {query.data && query.data.list.length > 0 ? (
          <div className="mt-7 flex flex-col gap-2">
            {query.data.list.map((item) => (
              <HistoryRow key={item.vod_id} item={item} />
            ))}
          </div>
        ) : null}
      </main>
    </AuthGate>
  );
}
