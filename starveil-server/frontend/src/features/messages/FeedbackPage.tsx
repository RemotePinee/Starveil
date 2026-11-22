import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, ChatCircleText, PaperPlaneTilt } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { api, ApiError } from '@/shared/api/client';
import { EmptyState, ErrorState, RailSkeleton } from '@/shared/ui/States';
import { PageHeader } from '@/shared/ui/PageHeader';
import { buttonClass } from '@/shared/ui/Button';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';

type Gbook = {
  gbook_id: number;
  content: string;
  user_nick_name: string;
  created_at: number;
};

const fetchGbook = () => api.get<{ list: Gbook[] }>('v1.gbook', { limit: 20 });

export function FeedbackPage() {
  const queryClient = useQueryClient();
  const [content, setContent] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const list = useQuery({ queryKey: ['gbook'], queryFn: fetchGbook, staleTime: 60 * 1000, retry: 1 });
  const showListLoading = useDelayedLoading(list.isLoading);
  const submit = useMutation({
    mutationFn: () => api.post<string>('v1.gbook', { content: content.trim() }),
    onSuccess: () => {
      setContent('');
      setNotice('留言已提交');
      setError('');
      void queryClient.invalidateQueries({ queryKey: ['gbook'] });
    },
    onError: (err) => {
      setNotice('');
      setError(err instanceof ApiError ? err.message : '提交失败，请稍后重试');
    },
  });

  return (
    <AuthGate title="登录后留言" hint="反馈会进入留言板，由人工查看。">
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
            title="留言反馈"
            lead="遇到播放、账号或支付问题，写在这里。"
          />

          <section className="surface-panel mt-10 p-5 md:p-6">
            <textarea
              value={content}
              onChange={(event) => setContent(event.target.value.slice(0, 500))}
              rows={6}
              aria-label="留言内容"
              placeholder="尽量写清楚发生了什么、在哪个页面、什么时候"
              className="w-full resize-y rounded-card bg-canvas px-4 py-3.5 text-body leading-7 text-primary outline-none transition placeholder:text-tertiary focus:bg-sunken"
            />
            <div className="mt-3 flex items-center justify-between gap-3">
              <span className="font-mono text-micro text-tertiary">{content.length} / 500</span>
              <button
                type="button"
                disabled={submit.isPending || !content.trim()}
                onClick={() => {
                  setError('');
                  submit.mutate();
                }}
                className={buttonClass('primary', 'md')}
              >
                <PaperPlaneTilt className="size-4" aria-hidden />
                {submit.isPending ? '提交中…' : '提交留言'}
              </button>
            </div>
            {error ? <p className="mt-4 rounded-control bg-danger/10 px-3.5 py-2.5 text-kicker text-danger">{error}</p> : null}
            {notice ? <p className="mt-4 rounded-control bg-accent-soft px-3.5 py-2.5 text-kicker text-accent">{notice}</p> : null}
          </section>

          <section className="mt-12">
            <h2 className="display-title flex items-center gap-2.5 text-heading text-primary">
              <ChatCircleText className="size-5 text-accent" aria-hidden />
              最近留言
            </h2>
            {list.isError ? (
              <div className="mt-5">
                <ErrorState message="留言加载失败" onRetry={() => void list.refetch()} />
              </div>
            ) : null}
            {showListLoading ? (
              <div className="mt-5">
                <RailSkeleton count={2} />
              </div>
            ) : null}
            {list.data && list.data.list.length === 0 ? (
              <div className="mt-5">
                <EmptyState title="还没有留言" hint="你的反馈会出现在这里" compact />
              </div>
            ) : null}
            <div className="mt-5 flex flex-col gap-2.5">
              {(list.data?.list ?? []).map((item) => (
                <article key={item.gbook_id} className="rounded-card bg-surface p-5">
                  <div className="flex items-center justify-between gap-3">
                    <p className="text-micro text-secondary">{item.user_nick_name || '匿名'}</p>
                    <span className="text-micro text-tertiary">
                      {item.created_at ? new Date(item.created_at * 1000).toLocaleDateString('zh-CN') : ''}
                    </span>
                  </div>
                  <p className="mt-2.5 whitespace-pre-line text-kicker leading-6 text-primary">{item.content}</p>
                </article>
              ))}
            </div>
          </section>
        </div>
      </main>
    </AuthGate>
  );
}
