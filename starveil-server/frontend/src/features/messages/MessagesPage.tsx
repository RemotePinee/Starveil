import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Bell, CheckCircle } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { fetchMessages, markMessagesRead } from './api';

function actionHref(type: string, value: string): string | null {
  if (type === 'vod' && /^\d+$/.test(value)) return `/vod/${value}`;
  if (type === 'url' && value.startsWith('/')) return value;
  return null;
}

function when(ts: number): string {
  if (!Number.isFinite(ts) || ts <= 0) return '';
  return new Date(ts * 1000).toLocaleDateString('zh-CN');
}

export function MessagesPage() {
  const queryClient = useQueryClient();
  const query = useQuery({ queryKey: ['messages'], queryFn: fetchMessages, staleTime: 60 * 1000, retry: 1 });
  const mark = useMutation({
    mutationFn: (ids: number[]) => markMessagesRead(ids),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['messages'] }),
  });
  const unread = query.data?.list.filter((item) => !item.read).map((item) => item.id) ?? [];

  return (
    <AuthGate title="登录后查看消息" hint="公告与系统通知都跟账号绑定。">
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <div className="mt-3 flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="text-kicker tracking-[0.18em] text-aqua">MESSAGES</p>
            <h1 className="mt-2 text-3xl font-semibold text-ink-50">消息</h1>
            <p className="mt-1 text-kicker text-ink-300">{query.data ? `${query.data.unread} 条未读` : '加载中…'}</p>
          </div>
          {unread.length > 0 ? (
            <button
              type="button"
              onClick={() => mark.mutate(unread)}
              disabled={mark.isPending}
              className="inline-flex items-center gap-2 rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 transition hover:border-aqua disabled:opacity-50"
            >
              <CheckCircle className="size-4" aria-hidden />
              全部标为已读
            </button>
          ) : null}
        </div>

        {query.isError ? <div className="mt-8"><ErrorState message="消息加载失败" onRetry={() => void query.refetch()} /></div> : null}
        {query.data && query.data.list.length === 0 ? <div className="mt-8"><EmptyState title="没有消息" hint="有公告或系统通知时会出现在这里" /></div> : null}

        <div className="mt-7 flex flex-col gap-2">
          {(query.data?.list ?? []).map((item) => {
            const href = actionHref(item.action_type, item.action_value);
            const body = (
              <div className={`rounded-card border p-4 transition ${item.read ? 'border-ink-700 bg-ink-900/30' : 'border-aqua/40 bg-aqua/5'}`}>
                <div className="flex items-center gap-2">
                  {!item.read ? <span className="size-1.5 rounded-pill bg-aqua" aria-hidden /> : <Bell className="size-3.5 text-ink-500" aria-hidden />}
                  <p className="min-w-0 flex-1 truncate text-body font-semibold text-ink-50">{item.title || item.kind || '通知'}</p>
                  <span className="text-micro text-ink-500">{when(item.created_at)}</span>
                </div>
                <p className="mt-2 whitespace-pre-line text-kicker leading-6 text-ink-300">{item.content}</p>
                {item.cta ? <p className="mt-2 text-micro text-aqua">{item.cta}</p> : null}
              </div>
            );
            return href ? <a key={item.id} href={href}>{body}</a> : <div key={item.id}>{body}</div>;
          })}
        </div>
      </main>
    </AuthGate>
  );
}
