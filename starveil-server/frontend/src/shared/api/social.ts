import { api } from './client';
import type { CommentItem, CommentVoteResult, Danmu } from './types';

/** 弹幕与评论：只做接口封装，文案与频控提示留在页面。 */

export const socialKeys = {
  all: ['social'] as const,
  danmu: (vodId: number, sid: number, nid: number) => [...socialKeys.all, 'danmu', vodId, sid, nid] as const,
  comments: (vodId: number, page: number) => [...socialKeys.all, 'comments', vodId, page] as const,
};

/** 一集的全部可见弹幕；pending 的是自己待审的那几条。 */
export const fetchDanmu = (vodId: number, sid: number, nid: number) =>
  api.get<{ total: number; list: Danmu[] }>('v1.danmu', { vod_id: vodId, sid, nid, limit: 500 });

export type DanmuDraft = {
  vodId: number;
  sid: number;
  nid: number;
  text: string;
  at: number;
  type: number;
  color: string;
};

/**
 * 发弹幕。颜色由页面从 CSS token 解析成 #RRGGBB 后传入；
 * 页面写令牌名，不写颜色字面量。
 */
export const sendDanmu = (draft: DanmuDraft) =>
  api.post<null>('v1.danmu/add', {
    vod_id: draft.vodId,
    sid: draft.sid,
    nid: draft.nid,
    text: draft.text,
    at: draft.at.toFixed(2),
    type: draft.type,
    color: draft.color,
    client_msg_id: crypto.randomUUID(),
  });

export const fetchComments = (vodId: number, page: number, limit = 20) =>
  api.get<{ total: number; page: number; limit: number; list: CommentItem[] }>('v1.comment', {
    vod_id: vodId,
    page,
    limit,
  });

export const postComment = (vodId: number, content: string, replyTo = 0) =>
  api.post<null>('v1.comment', {
    vod_id: vodId,
    content,
    ...(replyTo > 0 ? { reply_to: replyTo } : {}),
  });

export const voteComment = (commentId: number, vote: 1 | -1) =>
  api.post<CommentVoteResult>('v1.comment/vote', { comment_id: commentId, vote });
