import { describe, expect, it } from 'vitest';
import type { CommentItem } from '@/shared/api/types';
import {
  applyOptimisticCommentVote,
  patchCommentInPage,
  reconcileCommentVote,
} from './commentModel';

const baseComment: CommentItem = {
  comment_id: 10,
  content: '剧情不错',
  user_nick_name: '影迷',
  user_portrait: '',
  created_at: 1763318400,
  up_count: 3,
  down_count: 1,
  my_vote: 0,
};

describe('评论赞踩乐观更新', () => {
  it('未表态时点赞 +1 并标记 my_vote=1，再点一次取消', () => {
    const liked = applyOptimisticCommentVote(baseComment, 1);
    expect(liked).toMatchObject({ up_count: 4, down_count: 1, my_vote: 1 });

    const cancelled = applyOptimisticCommentVote(liked, 1);
    expect(cancelled).toMatchObject({ up_count: 3, down_count: 1, my_vote: 0 });
  });

  it('已点赞时改点踩，会赞 -1、踩 +1 并切换态度', () => {
    const liked = applyOptimisticCommentVote(baseComment, 1);
    const switched = applyOptimisticCommentVote(liked, -1);
    expect(switched).toMatchObject({ up_count: 3, down_count: 2, my_vote: -1 });
  });

  it('计数为 0 时减票不会出现负数', () => {
    const zero: CommentItem = { ...baseComment, up_count: 0, down_count: 0, my_vote: 1 };
    const next = applyOptimisticCommentVote(zero, 1);
    expect(next.up_count).toBe(0);
    expect(next.my_vote).toBe(0);
  });

  it('patchCommentInPage 只更新目标评论并以服务端结果对齐', () => {
    const page = { total: 1, page: 1, limit: 10, list: [baseComment] };
    const updated = patchCommentInPage(page, 10, (c) =>
      reconcileCommentVote(c, { comment_id: 10, up_count: 9, down_count: 2, my_vote: -1 }),
    );
    expect(updated?.list[0]).toMatchObject({ up_count: 9, down_count: 2, my_vote: -1 });
  });
});
