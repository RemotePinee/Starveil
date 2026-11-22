import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ChatCircle, NotePencil, ThumbsDown, ThumbsUp, UserCircle } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { fetchComments, postComment, socialKeys } from '@/shared/api/social';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';

const PAGE_SIZE = 10;

function when(ts: number): string {
  if (!ts) return '';
  return new Date(ts * 1000).toLocaleString('zh-CN', { hour12: false });
}

export function CommentsPanel({ vodId, embedded = false }: { vodId: number; embedded?: boolean }) {
  const session = useSession();
  const queryClient = useQueryClient();
  const [page, setPage] = useState(1);
  const [content, setContent] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => setPage(1), [vodId]);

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
    <section className={embedded ? '' : 'mt-[var(--spacing-section)]'}>
      <div className="flex items-center gap-3">
        <ChatCircle className="size-7 text-primary" weight="fill" aria-hidden />
        <h2 className="display-title text-heading text-primary">评论区</h2>
        <span className="text-heading text-tertiary">({total})</span>
      </div>

      {session.data ? (
        <form
          className="comment-compose mt-6 p-4"
          onSubmit={(event) => {
            event.preventDefault();
            if (content.trim()) submit.mutate();
          }}
        >
          <textarea
            value={content}
            onChange={(event) => setContent(event.target.value)}
            maxLength={500}
            rows={2}
            placeholder="说点什么…（至少 2 个字，审核通过后可见）"
            aria-label="评论内容"
            className="w-full resize-none bg-transparent px-1 py-1 text-body text-primary outline-none placeholder:text-tertiary"
          />
          <div className="mt-2 flex items-center justify-between gap-3">
            <p className="truncate text-micro text-tertiary">{notice}</p>
            <button
              type="submit"
              disabled={submit.isPending || content.trim().length < 2}
              className={buttonClass('primary', 'sm')}
            >
              {submit.isPending ? '提交中…' : '发表评论'}
            </button>
          </div>
        </form>
      ) : (
        <div className="comment-compose mt-6 flex min-h-18 items-center gap-4 px-6">
          <div className="flex flex-1 flex-wrap items-center justify-center gap-1.5 text-body text-secondary">
            您还未
            <Link
              to="/login"
              search={{ redirect: location.pathname }}
              className="rounded-sm border border-primary/50 px-1.5 py-0.5 text-body text-primary transition-colors hover:border-primary"
            >
              登录
            </Link>
            请登录后发表评论
          </div>
          <Link
            to="/me/feedback"
            className="flex shrink-0 items-center gap-1.5 text-body text-secondary transition-colors hover:text-primary"
          >
            <NotePencil className="size-5" aria-hidden />
            写长文
          </Link>
        </div>
      )}

      <div className="mt-6">
        {query.isLoading ? <div className="mt-5 h-24 animate-pulse rounded-card bg-raised" /> : null}
        {query.isError ? <ErrorState message="评论加载失败" onRetry={() => void query.refetch()} /> : null}
        {!query.isLoading && !query.isError && list.length === 0 ? (
          <EmptyState title="还没有评论" hint="审核通过的第一条可能就是你" compact />
        ) : null}
        {list.map((item) => (
          <article key={item.comment_id} className="border-b border-primary/10 py-5">
            <div className="flex items-center gap-3">
              {item.user_portrait ? (
                <img src={item.user_portrait} alt="" className="size-12 rounded-pill object-cover" loading="lazy" />
              ) : (
                <span className="grid size-12 place-items-center rounded-pill bg-raised text-tertiary">
                  <UserCircle className="size-8" aria-hidden />
                </span>
              )}
              <div className="min-w-0">
                <p className="truncate text-body text-secondary">{item.user_nick_name || '匿名用户'}</p>
                <p className="mt-0.5 font-mono text-micro text-tertiary">{when(item.created_at)}</p>
              </div>
            </div>
            <p className="comment-body mt-4 whitespace-pre-wrap break-words leading-7 text-primary">{item.content}</p>
            <div className="mt-3 flex items-center gap-12 text-body text-secondary">
              <span className="flex items-center gap-1.5">
                <ThumbsUp className="size-4" aria-hidden />0
              </span>
              <span className="flex items-center gap-1.5">
                <ThumbsDown className="size-4" aria-hidden />0
              </span>
              <span className="flex items-center gap-1.5">
                <ChatCircle className="size-4" aria-hidden />
                回复
              </span>
            </div>
          </article>
        ))}
      </div>

      {pages > 1 ? (
        <div className="mt-6 flex items-center justify-center gap-3">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => setPage((value) => Math.max(1, value - 1))}
            className="h-9 rounded-control bg-raised px-4 text-micro text-primary transition-colors enabled:hover:bg-overlay disabled:opacity-35"
          >
            上一页
          </button>
          <span className="font-mono text-micro text-tertiary">
            {page} / {pages}
          </span>
          <button
            type="button"
            disabled={page >= pages}
            onClick={() => setPage((value) => Math.min(pages, value + 1))}
            className="h-9 rounded-control bg-raised px-4 text-micro text-primary transition-colors enabled:hover:bg-overlay disabled:opacity-35"
          >
            下一页
          </button>
        </div>
      ) : null}
    </section>
  );
}
