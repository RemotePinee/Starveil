import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Bell, CheckCircle } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { EmptyState, ErrorState, RailSkeleton } from '@/shared/ui/States';
import { PageHeader } from '@/shared/ui/PageHeader';
import { buttonClass } from '@/shared/ui/Button';
import { fetchMessages, markMessagesRead } from './api';
import { safeInternalPath } from '@/shared/lib/format';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';

function actionHref(type: string, value: string): string | null {
  if (type === 'vod' && /^\d+$/.test(value)) return `/detail/${value}`;
  if (type === 'url') return safeInternalPath(value) || null;
  return null;
}

function when(ts: number): string {
  if (!Number.isFinite(ts) || ts <= 0) return '';
  return new Date(ts * 1000).toLocaleDateString('zh-CN');
}

export function MessagesPage() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const query = useQuery({ queryKey: ['messages'], queryFn: fetchMessages, staleTime: 60 * 1000, retry: 1 });
  const showLoading = useDelayedLoading(query.isLoading);
  const mark = useMutation({
    mutationFn: (ids: number[]) => markMessagesRead(ids),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['messages'] }),
  });
  const unread = query.data?.list.filter((item) => !item.read).map((item) => item.id) ?? [];

  return (
    <AuthGate title="登录后查看消息" hint="公告与系统通知都跟账号绑定。">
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
            title="消息"
            lead={query.data ? `${query.data.unread} 条未读，公告与系统通知都在这里。` : '公告与系统通知都在这里。'}
            actions={
              unread.length > 0 ? (
                <button
                  type="button"
                  onClick={() => mark.mutate(unread)}
                  disabled={mark.isPending}
                  className={buttonClass('secondary', 'md')}
                >
                  <CheckCircle className="size-4" aria-hidden />
                  全部标为已读
                </button>
              ) : null
            }
          />

          <div className="mt-10">
            {query.isError ? <ErrorState message="消息加载失败" onRetry={() => void query.refetch()} /> : null}
            {showLoading ? <RailSkeleton count={3} /> : null}
            {query.data && query.data.list.length === 0 ? (
              <EmptyState title="没有消息" hint="有公告或系统通知时会出现在这里" />
            ) : null}

            <div className="flex flex-col gap-2.5">
              {(query.data?.list ?? []).map((item) => {
                const href = actionHref(item.action_type, item.action_value);
                const body = (
                  <div
                    className={`rounded-card p-5 transition-colors ${
                      item.read ? 'bg-surface hover:bg-raised' : 'bg-accent-soft hover:bg-accent-soft/70'
                    }`}
                  >
                    <div className="flex items-center gap-2.5">
                      {!item.read ? (
                        <span className="size-1.5 rounded-pill bg-accent" aria-hidden />
                      ) : (
                        <Bell className="size-3.5 text-tertiary" aria-hidden />
                      )}
                      <p className="min-w-0 flex-1 truncate text-body font-medium text-primary">
                        {item.title || item.kind || '通知'}
                      </p>
                      <span className="text-micro text-tertiary">{when(item.created_at)}</span>
                    </div>
                    <p className="mt-2.5 whitespace-pre-line text-kicker leading-6 text-secondary">{item.content}</p>
                    {item.cta ? <p className="mt-3 text-micro text-accent">{item.cta}</p> : null}
                  </div>
                );
                return href ? (
                  <a
                    key={item.id}
                    href={href}
                    className="block"
                    onClick={(event) => {
                      event.preventDefault();
                      void navigate({ href });
                    }}
                  >
                    {body}
                  </a>
                ) : (
                  <div key={item.id}>{body}</div>
                );
              })}
            </div>
          </div>
        </div>
      </main>
    </AuthGate>
  );
}
