import { api } from './client';
import type { PlayInfo, TrySee, VodDetail, WatchProgress } from './types';

/** 播放链路的所有接口；页面只从这里取，禁止自己拼路径。 */

export const watchKeys = {
  all: ['watch'] as const,
  detail: (vodId: number) => [...watchKeys.all, 'detail', vodId] as const,
  play: (vodId: number, sid: number, nid: number) => [...watchKeys.all, 'play', vodId, sid, nid] as const,
  trySee: (vodId: number, nid: number) => [...watchKeys.all, 'trysee', vodId, nid] as const,
  progress: (vodId: number, nid: number) => [...watchKeys.all, 'progress', vodId, nid] as const,
  latestProgress: (vodId: number) => [...watchKeys.all, 'progress-latest', vodId] as const,
};

export const fetchVodDetail = (vodId: number) =>
  api.get<VodDetail>('v1.vod/detail', { vod_id: vodId, rel_limit: 20 });

export const fetchPlayInfo = (vodId: number, sid: number, nid: number) =>
  api.get<PlayInfo>('v1.vod/playUrl', { vod_id: vodId, sid, nid });

export const fetchTrySee = (vodId: number, nid: number) =>
  api.get<TrySee>('v1.user/checkVodTrySee', { id: vodId, nid });

/** 单集解锁：`episode_index` 是集号（与 nid 同值），不是列表下标。 */
export const unlockEpisode = (vodId: number, nid: number) =>
  api.post<PlayInfo>('v1.shortPlay/unlock', { vod_id: vodId, episode_index: nid });

/**
 * 精确断点；未登录返回 401，调用方只在有会话时查询。
 *
 * 多源同剧归并 PR#13 之后：后端按 (account_id, vod_id, episode_no) 存多条断点，
 * 带 nid 精确取该集；不带 nid 时后端返回该片最近更新的一条（旧客户端兼容路径，
 * 前端始终带 nid）。
 */
export const fetchWatchProgress = (vodId: number, nid: number) =>
  api.get<WatchProgress>('v1.vod/videoProgress', { vod_id: vodId, nid });

/** 取该影片最近一次观看的集与进度（详情页“继续观看”入口使用）。 */
export const fetchLatestWatchProgress = (vodId: number) =>
  api.get<WatchProgress>('v1.vod/videoProgress', { vod_id: vodId });

export type SaveProgressInput = {
  vodId: number;
  sid: number;
  nid: number;
  positionSec: number;
  vodName: string;
  vodPic: string;
};

export const saveWatchProgress = (input: SaveProgressInput, options?: { keepalive?: boolean }) =>
  api.post<string>(
    'v1.vod/videoProgress',
    {
      vod_id: input.vodId,
      source_index: input.sid,
      episode_index: input.nid,
      progress: Math.max(0, Math.floor(input.positionSec)),
      vod_name: input.vodName,
      vod_pic: input.vodPic,
    },
    options,
  );

/** 观看秒数是增量口径，重复提交累计值会被当成新增时长。 */
export const addViewSeconds = (seconds: number, options?: { keepalive?: boolean }) =>
  api.post<{ score: string }>(
    'v1.user/viewSeconds',
    { view_seconds: Math.max(0, Math.floor(seconds)) },
    options,
  );

/** 起播上报一次（累计进 vod_play_daily，榜单热度来源）。 */
export const recordVodPlay = (vodId: number) =>
  api.post<{ ok: boolean }>('v1.vod/play', { vod_id: vodId });

/** 线路播放异常上报（匿名可用，后端按账号/IP 做 30 秒冷却）。 */
export const reportLineFailure = (vodId: number, sid: number, nid: number) =>
  api.post<{ ok: boolean; fail_count: number; status: string }>('v1.vod/lineFeedback', {
    vod_id: vodId,
    sid,
    nid,
  });
