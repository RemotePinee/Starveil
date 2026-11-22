import { api } from './client';
import type { LivePage, Page, Progress, Topic } from './types';

/**
 * 首页与发现页共用的公开/登录态接口。
 *
 * 放在 shared 而不是让 home 直接 import account/live/topic 的 feature API：
 * 依赖方向闸门禁止跨 feature，首页也不应该为了三块数据反向依赖三个页面模块。
 */
export const fetchHistory = () => api.get<{ list: Progress[] }>('v1.user/videoProgressList');

export const fetchLive = (group: string) =>
  api.get<LivePage>('v1.zhibo', { limit: 60, group: group || undefined });

export const fetchTopics = () => api.get<Page<Topic>>('v1.topic/topicList', { limit: 50 });
