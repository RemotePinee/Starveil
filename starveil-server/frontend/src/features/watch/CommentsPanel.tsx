import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ChatCircle } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { fetchComments, postComment, socialKeys } from '@/shared/api/social';
import { EmptyState, ErrorState } from '@/shared/ui/States';

const PAGE_SIZE = 20;

function when(ts: number): string {
  if (!ts) return '';
  return new Date(ts * 1000).toLocaleString('zh-CN', { hour12: false });
}

export function CommentsPanel({ vodId }: { vodId: number }) {
  const session = useSession();
  const queryClient = useQueryClient();
  const [page, setPage] = useState(1);
  const [content, setContent] = useState('');
  const [notice, setNotice] = useState('');

  const query = useQuery({
    queryKey: socialKeys.comments(vodId, page),
    queryFn: () => fetchComments(vodId, page, PAGE_SIZE),
    enabled: vodId > 0,
    retry: 1,
  });

  const submit = useMutation({
    mutationFn: () => postComment(vodId, content.trim()),
    onSuccess: () => {
      setContent('');
      setNotice('评论已提交，审核通过后可见');
      setPage(1);
      void queryClient.invalidateQueries({ queryKey: socialKeys.comments(vodId, 1) });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 401) {
        setNotice('请先登录后再评论');
        return;
      }
      setNotice(error instanceof ApiError ? error.message : '评论发送失败');
    },
  });

  const total = query.data?.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const list = query.data?.list ?? [];

  return (
    <section className="mt-8">
      <div className="flex items-center gap-2">
        <ChatCircle className="size-4 text-aqua" aria-hidden />
        <h2 className="text-title font-semibold text-ink-50">评论</h2>
        <span className="text-micro text-ink-500">{total > 0 ? `共 ${total} 条` : ''}</span>
      </div>

      {session.data ? (
        <form
          className="mt-3"
          onSubmit={(event) => {
            event.preventDefault();
            if (content.trim()) submit.mutate();
          }}
        >
          <textarea
            value={content}
            onChange={(event) => setContent(event.target.value)}
            maxLength={500}
            rows={3}
            placeholder="说点什么…（至少 2 个字，审核通过后可见）"
            aria-label="评论内容"
            className="w-full rounded-card border border-ink-600 bg-page px-3 py-2 text-body text-ink-100 outline-none transition placeholder:text-ink-500 focus:border-aqua"
          />
          <div className="mt-2 flex items-center justify-between">
            <p className="text-micro text-ink-500">{notice}</p>
            <button
              type="submit"
              disabled={submit.isPending || content.trim().length < 2}
              className="rounded-pill bg-aqua px-4 py-2 text-kicker font-semibold text-void transition hover:bg-aqua-soft disabled:cursor-not-allowed disabled:opacity-40"
            >
              {submit.isPending ? '提交中…' : '发表评论'}
            </button>
          </div>
        </form>
      ) : (
        <p className="mt-3 rounded-card border border-ink-700 bg-ink-900/40 px-4 py-3 text-kicker text-ink-300">
          游客可以看评论，
          <Link to="/login" className="text-aqua underline-offset-4 hover:underline">
            登录
          </Link>
          后参与讨论。
        </p>
      )}

      <div className="mt-4 space-y-3">
        {query.isLoading ? <div className="h-24 animate-pulse rounded-card bg-ink-800" /> : null}
        {query.isError ? (
          <ErrorState message="评论加载失败" onRetry={() => void query.refetch()} />
        ) : null}
        {!query.isLoading && !query.isError && list.length === 0 ? (
          <EmptyState title="还没有评论" hint="审核通过的第一条可能就是你" />
        ) : null}
        {list.map((item) => (
          <article key={item.comment_id} className="rounded-card border border-ink-700 bg-ink-900/40 p-4">
            <div className="flex items-center gap-2">
              {item.user_portrait ? (
                <img src={item.user_portrait} alt="" className="size-6 rounded-pill object-cover" loading="lazy" />
              ) : (
                <span className="grid size-6 place-items-center rounded-pill bg-ink-800 text-micro text-ink-300">
                  {item.user_nick_name.slice(0, 1) || '?'}
                </span>
              )}
              <span className="text-kicker text-ink-100">{item.user_nick_name || '匿名用户'}</span>
              <span className="text-micro text-ink-500">{when(item.created_at)}</span>
            </div>
            <p className="mt-2 whitespace-pre-wrap break-words text-body leading-6 text-ink-300">{item.content}</p>
          </article>
        ))}
      </div>

      {pages > 1 ? (
        <div className="mt-4 flex items-center justify-center gap-3">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => setPage((value) => Math.max(1, value - 1))}
            className="rounded-pill border border-ink-600 px-4 py-1.5 text-micro text-ink-100 transition hover:border-aqua disabled:opacity-40"
          >
            上一页
          </button>
          <span className="text-micro text-ink-500">
            {page} / {pages}
          </span>
          <button
            type="button"
            disabled={page >= pages}
            onClick={() => setPage((value) => Math.min(pages, value + 1))}
            className="rounded-pill border border-ink-600 px-4 py-1.5 text-micro text-ink-100 transition hover:border-aqua disabled:opacity-40"
          >
            下一页
          </button>
        </div>
      ) : null}
    </section>
  );
}
