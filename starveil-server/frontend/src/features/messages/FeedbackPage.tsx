import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, ChatCircleText, PaperPlaneTilt } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { api, ApiError } from '@/shared/api/client';
import { EmptyState, ErrorState } from '@/shared/ui/States';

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
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <p className="mt-3 text-kicker tracking-[0.18em] text-aqua">FEEDBACK</p>
        <h1 className="mt-2 text-3xl font-semibold text-ink-50">留言反馈</h1>
        <p className="mt-2 text-kicker text-ink-300">遇到播放、账号或支付问题，写在这里。</p>

        <section className="mt-7 rounded-card border border-ink-700 bg-ink-900/40 p-5">
          <textarea
            value={content}
            onChange={(event) => setContent(event.target.value.slice(0, 500))}
            rows={5}
            aria-label="留言内容"
            placeholder="尽量写清楚发生了什么、在哪个页面、什么时候"
            className="w-full resize-y rounded-control border border-ink-600 bg-ink-850 px-3 py-3 text-body leading-6 text-ink-50 placeholder:text-ink-500 focus:border-aqua focus:outline-none"
          />
          <div className="mt-3 flex items-center justify-between gap-3">
            <span className="text-micro text-ink-500">{content.length} / 500</span>
            <button
              type="button"
              disabled={submit.isPending || !content.trim()}
              onClick={() => { setError(''); submit.mutate(); }}
              className="inline-flex items-center gap-2 rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void disabled:opacity-50"
            >
              <PaperPlaneTilt className="size-4" aria-hidden />
              {submit.isPending ? '提交中…' : '提交留言'}
            </button>
          </div>
          {error ? <p className="mt-3 rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}
          {notice ? <p className="mt-3 rounded-control bg-aqua/10 px-3 py-2 text-kicker text-aqua-soft">{notice}</p> : null}
        </section>

        <section className="mt-8">
          <h2 className="flex items-center gap-2 text-title font-semibold text-ink-50">
            <ChatCircleText className="size-5 text-aqua" aria-hidden />
            最近留言
          </h2>
          {list.isError ? <div className="mt-4"><ErrorState message="留言加载失败" onRetry={() => void list.refetch()} /></div> : null}
          {list.data && list.data.list.length === 0 ? <div className="mt-4"><EmptyState title="还没有留言" hint="你的反馈会出现在这里" /></div> : null}
          <div className="mt-4 flex flex-col gap-2">
            {(list.data?.list ?? []).map((item) => (
              <article key={item.gbook_id} className="rounded-card border border-ink-700 bg-ink-900/30 p-4">
                <div className="flex items-center justify-between gap-3">
                  <p className="text-micro text-ink-300">{item.user_nick_name || '匿名'}</p>
                  <span className="text-micro text-ink-500">
                    {item.created_at ? new Date(item.created_at * 1000).toLocaleDateString('zh-CN') : ''}
                  </span>
                </div>
                <p className="mt-2 whitespace-pre-line text-kicker leading-6 text-ink-100">{item.content}</p>
              </article>
            ))}
          </div>
        </section>
      </main>
    </AuthGate>
  );
}
