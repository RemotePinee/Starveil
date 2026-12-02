import type { CommentItem, CommentVoteResult } from '@/shared/api/types';

export type CommentPageData = {
  total: number;
  page: number;
  limit: number;
  list: CommentItem[];
};

/**
 * 本地乐观计算一次赞踩点击后的评论数据：
 * - 点同一方向：取消投票并计数 -1
 * - 未投过：记上投票并计数 +1
 * - 切方向：旧方向 -1、新方向 +1
 */
export function applyOptimisticCommentVote(item: CommentItem, clicked: 1 | -1): CommentItem {
  const prevVote = item.my_vote ?? 0;
  let up = item.up_count ?? 0;
  let down = item.down_count ?? 0;

  if (prevVote === 1) up = Math.max(0, up - 1);
  if (prevVote === -1) down = Math.max(0, down - 1);

  const nextVote = prevVote === clicked ? 0 : clicked;
  if (nextVote === 1) up += 1;
  if (nextVote === -1) down += 1;

  return {
    ...item,
    up_count: up,
    down_count: down,
    my_vote: nextVote,
  };
}

export function patchCommentInPage(
  pageData: CommentPageData | undefined,
  commentId: number,
  updater: (item: CommentItem) => CommentItem,
): CommentPageData | undefined {
  if (!pageData) return pageData;
  return {
    ...pageData,
    list: pageData.list.map((item) => (item.comment_id === commentId ? updater(item) : item)),
  };
}

export function reconcileCommentVote(item: CommentItem, server: CommentVoteResult): CommentItem {
  return {
    ...item,
    up_count: server.up_count,
    down_count: server.down_count,
    my_vote: server.my_vote,
  };
}
