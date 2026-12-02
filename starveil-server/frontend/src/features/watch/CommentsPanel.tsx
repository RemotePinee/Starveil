import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ChatCircle, NotePencil, ThumbsDown, ThumbsUp, X } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { fetchComments, postComment, socialKeys, voteComment } from '@/shared/api/social';
import type { CommentItem } from '@/shared/api/types';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { UserAvatar } from '@/shared/ui/UserAvatar';
import {
  applyOptimisticCommentVote,
  patchCommentInPage,
  reconcileCommentVote,
  type CommentPageData,
} from './commentModel';

const PAGE_SIZE = 10;

type ItemNotice = {
  commentId: number;
  text: string;
  needLogin?: boolean;
};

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
  const [replyTarget, setReplyTarget] = useState<CommentItem | null>(null);
  const [replyText, setReplyText] = useState('');
  const [itemNotice, setItemNotice] = useState<ItemNotice | null>(null);
  const [votingId, setVotingId] = useState<number | null>(null);

  useEffect(() => {
    setPage(1);
    setReplyTarget(null);
    setReplyText('');
    setItemNotice(null);
  }, [vodId]);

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

  const submitReply = useMutation({
    mutationFn: ({ targetId, text }: { targetId: number; text: string }) =>
      postComment(vodId, text, targetId),
    onSuccess: (_data, vars) => {
      setReplyText('');
      setReplyTarget(null);
      setItemNotice({ commentId: vars.targetId, text: '回复已提交，审核通过后可见' });
      setNotice('回复已提交，审核通过后可见');
      setPage(1);
      void queryClient.invalidateQueries({ queryKey: socialKeys.comments(vodId, 1) });
    },
    onError: (error, vars) => {
      if (error instanceof ApiError && error.code === 401) {
        setItemNotice({ commentId: vars.targetId, text: '请先登录后再回复', needLogin: true });
        return;
      }
      setItemNotice({
        commentId: vars.targetId,
        text: error instanceof ApiError ? error.message : '回复发送失败',
      });
    },
  });

  const voteMutation = useMutation({
    mutationFn: ({ commentId, vote }: { commentId: number; vote: 1 | -1 }) =>
      voteComment(commentId, vote),
    onMutate: async ({ commentId, vote }) => {
      const key = socialKeys.comments(vodId, page);
      await queryClient.cancelQueries({ queryKey: key });
      const prev = queryClient.getQueryData<CommentPageData>(key);
      setVotingId(commentId);
      setItemNotice(null);
      queryClient.setQueryData<CommentPageData>(key, (old) =>
        patchCommentInPage(old, commentId, (item) => applyOptimisticCommentVote(item, vote)),
      );
      return { prev, key };
    },
    onSuccess: (res) => {
      const key = socialKeys.comments(vodId, page);
      queryClient.setQueryData<CommentPageData>(key, (old) =>
        patchCommentInPage(old, res.comment_id, (item) => reconcileCommentVote(item, res)),
      );
    },
    onError: (error, vars, context) => {
      if (context?.prev) {
        queryClient.setQueryData(context.key, context.prev);
      }
      if (error instanceof ApiError && error.code === 401) {
        setItemNotice({ commentId: vars.commentId, text: '请先登录后再表态', needLogin: true });
        return;
      }
      setItemNotice({
        commentId: vars.commentId,
        text: error instanceof ApiError ? error.message : '操作失败，请稍后再试',
      });
    },
    onSettled: () => {
      setVotingId(null);
    },
  });

  function handleVote(commentId: number, vote: 1 | -1) {
    if (!session.data) {
      setItemNotice({
        commentId,
        text: vote === 1 ? '请先登录后再点赞' : '请先登录后再点踩',
        needLogin: true,
      });
      return;
    }
    voteMutation.mutate({ commentId, vote });
  }

  function handleReplyClick(item: CommentItem) {
    if (!session.data) {
      setItemNotice({ commentId: item.comment_id, text: '请先登录后再回复', needLogin: true });
      return;
    }
    setItemNotice(null);
    if (replyTarget?.comment_id === item.comment_id) {
      setReplyTarget(null);
      setReplyText('');
      return;
    }
    setReplyTarget(item);
    setReplyText('');
  }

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
        {list.map((item) => {
          const isReplying = replyTarget?.comment_id === item.comment_id;
          const liked = item.my_vote === 1;
          const disliked = item.my_vote === -1;
          const noticeForItem = itemNotice?.commentId === item.comment_id ? itemNotice : null;

          return (
            <article key={item.comment_id} className="border-b border-primary/10 py-5">
              <div className="flex items-center gap-3">
                <UserAvatar src={item.user_portrait} className="size-12" />
                <div className="min-w-0">
                  <p className="truncate text-body text-secondary">{item.user_nick_name || '匿名用户'}</p>
                  <p className="mt-0.5 font-mono text-micro text-tertiary">{when(item.created_at)}</p>
                </div>
              </div>

              {item.reply_to && item.reply_to > 0 ? (
                <div className="mt-3 rounded-control border-l-2 border-accent/60 bg-raised/60 px-3 py-2 text-micro text-secondary">
                  {item.reply_to_content ? (
                    <p className="line-clamp-2">
                      回复 <span className="font-medium text-primary">@{item.reply_to_name || '匿名用户'}</span>：
                      {item.reply_to_content}
                    </p>
                  ) : (
                    <p className="text-tertiary">回复原评论（已不可见）</p>
                  )}
                </div>
              ) : null}

              <p className="comment-body mt-4 whitespace-pre-wrap break-words leading-7 text-primary">{item.content}</p>

              <div className="mt-3 flex items-center gap-10 text-body text-secondary">
                <button
                  type="button"
                  aria-label="点赞评论"
                  aria-pressed={liked}
                  disabled={votingId === item.comment_id}
                  onClick={() => handleVote(item.comment_id, 1)}
                  className={`inline-flex cursor-pointer items-center gap-1.5 rounded-control py-1 transition-colors disabled:opacity-50 ${
                    liked ? 'text-accent' : 'text-secondary hover:text-primary'
                  }`}
                >
                  <ThumbsUp className="size-4" weight={liked ? 'fill' : 'regular'} aria-hidden />
                  <span className="tabular-nums">{item.up_count ?? 0}</span>
                </button>

                <button
                  type="button"
                  aria-label="点踩评论"
                  aria-pressed={disliked}
                  disabled={votingId === item.comment_id}
                  onClick={() => handleVote(item.comment_id, -1)}
                  className={`inline-flex cursor-pointer items-center gap-1.5 rounded-control py-1 transition-colors disabled:opacity-50 ${
                    disliked ? 'text-danger' : 'text-secondary hover:text-primary'
                  }`}
                >
                  <ThumbsDown className="size-4" weight={disliked ? 'fill' : 'regular'} aria-hidden />
                  <span className="tabular-nums">{item.down_count ?? 0}</span>
                </button>

                <button
                  type="button"
                  aria-expanded={isReplying}
                  onClick={() => handleReplyClick(item)}
                  className={`inline-flex cursor-pointer items-center gap-1.5 rounded-control py-1 transition-colors ${
                    isReplying ? 'text-accent' : 'text-secondary hover:text-primary'
                  }`}
                >
                  <ChatCircle className="size-4" weight={isReplying ? 'fill' : 'regular'} aria-hidden />
                  {isReplying ? '收起回复' : '回复'}
                </button>
              </div>

              {noticeForItem ? (
                <p className="mt-2 flex flex-wrap items-center gap-2 text-micro text-tertiary">
                  <span>{noticeForItem.text}</span>
                  {noticeForItem.needLogin ? (
                    <Link
                      to="/login"
                      search={{ redirect: location.pathname }}
                      className="text-accent underline underline-offset-2"
                    >
                      去登录
                    </Link>
                  ) : null}
                </p>
              ) : null}

              {isReplying && session.data ? (
                <form
                  className="comment-compose mt-3 p-3.5"
                  onSubmit={(event) => {
                    event.preventDefault();
                    const text = replyText.trim();
                    if (text.length < 2) return;
                    submitReply.mutate({ targetId: item.comment_id, text });
                  }}
                >
                  <div className="mb-2 flex items-center justify-between gap-2 text-micro text-tertiary">
                    <span className="truncate">回复 @{item.user_nick_name || '匿名用户'}</span>
                    <button
                      type="button"
                      aria-label="取消回复"
                      onClick={() => {
                        setReplyTarget(null);
                        setReplyText('');
                      }}
                      className="inline-flex cursor-pointer items-center gap-1 text-tertiary transition-colors hover:text-primary"
                    >
                      <X className="size-3.5" aria-hidden />
                      取消
                    </button>
                  </div>
                  <textarea
                    value={replyText}
                    onChange={(event) => setReplyText(event.target.value)}
                    maxLength={500}
                    rows={2}
                    autoFocus
                    placeholder={`回复 @${item.user_nick_name || '匿名用户'}…（至少 2 个字，审核通过后可见）`}
                    aria-label="回复内容"
                    className="w-full resize-none bg-transparent px-1 py-1 text-body text-primary outline-none placeholder:text-tertiary"
                  />
                  <div className="mt-2 flex items-center justify-end gap-2">
                    <button
                      type="submit"
                      disabled={submitReply.isPending || replyText.trim().length < 2}
                      className={buttonClass('primary', 'sm')}
                    >
                      {submitReply.isPending ? '发送中…' : '发送回复'}
                    </button>
                  </div>
                </form>
              ) : null}
            </article>
          );
        })}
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
