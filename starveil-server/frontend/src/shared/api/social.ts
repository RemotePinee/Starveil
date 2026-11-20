import { api } from './client';
import type { CommentItem, Danmu } from './types';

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
};

/**
 * 发弹幕。颜色留空由服务端补默认白——页面里不写颜色字面量，
 * 令牌闸门只允许 tokens.css 出现十六进制值。
 */
export const sendDanmu = (draft: DanmuDraft) =>
  api.post<null>('v1.danmu/add', {
    vod_id: draft.vodId,
    sid: draft.sid,
    nid: draft.nid,
    text: draft.text,
    at: draft.at.toFixed(2),
    type: draft.type,
    client_msg_id: crypto.randomUUID(),
  });

export const fetchComments = (vodId: number, page: number, limit = 20) =>
  api.get<{ total: number; page: number; limit: number; list: CommentItem[] }>('v1.comment', {
    vod_id: vodId,
    page,
    limit,
  });

export const postComment = (vodId: number, content: string) =>
  api.post<null>('v1.comment', { vod_id: vodId, content });
