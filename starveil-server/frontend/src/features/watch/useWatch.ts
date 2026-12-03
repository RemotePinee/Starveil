import { useCallback, useEffect, useRef } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useSession } from '@/shared/api/auth';
import {
  addViewSeconds,
  fetchPlayInfo,
  fetchTrySee,
  fetchVodDetail,
  fetchWatchProgress,
  recordVodPlay,
  saveWatchProgress,
  watchKeys,
} from '@/shared/api/play';
import type { VodDetail } from '@/shared/api/types';

const REPORT_INTERVAL = 15_000;
const shared = { retry: 1, staleTime: 30 * 1000 } as const;

/** 详情：线路与选集，播放页的骨架数据。 */
export function useWatchDetail(vodId: number) {
  return useQuery({
    queryKey: watchKeys.detail(vodId),
    queryFn: () => fetchVodDetail(vodId),
    enabled: vodId > 0,
    ...shared,
  });
}

/**
 * 播放地址：不进缓存层长期复用。
 *
 * 地址带签名有效期，到点会被 CDN 403；页面拿到 403 会主动重取一次，
 * 这里 `staleTime: 0` 保证重取拿到的是新签名而不是旧缓存。
 */
export function usePlayInfo(vodId: number, sid: number, nid: number) {
  return useQuery({
    queryKey: watchKeys.play(vodId, sid, nid),
    queryFn: () => fetchPlayInfo(vodId, sid, nid),
    enabled: vodId > 0 && nid > 0,
    staleTime: 0,
    retry: 1,
  });
}

/** 试看判定：能力位决定解锁面板画哪个按钮。 */
export function useTrySee(vodId: number, nid: number) {
  return useQuery({
    queryKey: watchKeys.trySee(vodId, nid),
    queryFn: () => fetchTrySee(vodId, nid),
    enabled: vodId > 0 && nid > 0,
    ...shared,
  });
}

/**
 * 断点续播：只在已登录时查询（接口对游客是 401）。
 *
 * 后端 PR#13 之后按 (account_id, vod_id, episode_no) 存多条断点，前端按 nid 精确查；
 * queryKey 带 nid 保证切集重新拉，不使用上一集的缓存。
 *
 * sid 不进 queryKey：同一集换线路不该丢断点（后端按集存，sid 只是"最近用哪条线路播"）。
 */
export function useResumePoint(vodId: number, _sid: number, nid: number): number {
  const session = useSession();
  const query = useQuery({
    queryKey: watchKeys.progress(vodId, nid),
    queryFn: () => fetchWatchProgress(vodId, nid),
    enabled: Boolean(session.data) && vodId > 0 && nid > 0,
    retry: false,
    staleTime: 0,
  });
  const stored = query.data;
  // 后端按 nid 精确返回；再校验一次 episode_index 防止旧客户端缓存兼容路径误命中。
  if (!stored || stored.episode_index !== nid) return 0;
  return stored.progress_sec > 0 ? stored.progress_sec : 0;
}

/**
 * 节流上报观看进度与观影时长，并在组件卸载时兜底上报一次当前进度。
 *
 * 切集保护：nid/sid 变化时重置 timeRef 与节流窗口。否则上一集的播放位置会残留，
 * 新一集还没真正起播时若触发上报（卸载兜底、暂停、节流窗口到点），
 * 就会用「旧位置 + 新集号」写库，表现就是切集从旧断点开始。
 */
export function useProgressReporter(vodId: number, sid: number, nid: number, detail?: VodDetail) {
  const session = useSession();
  const timeRef = useRef(0);
  const reportRef = useRef({ wall: 0 });
  /** 新一集是否已收到真实播放位置；未收到前拒绝上报，避免旧位置污染新集。 */
  const armedRef = useRef(false);

  // 切集/换线路：清空上一集的播放位置与节流状态
  useEffect(() => {
    timeRef.current = 0;
    armedRef.current = false;
    reportRef.current = { wall: 0 };
  }, [vodId, sid, nid]);

  const report = (position: number, force = false) => {
    if (!session.data || !detail) return;
    // 新一集还没拿到真实播放位置前不上报；position>0 即视为已起播
    if (!armedRef.current) {
      if (position <= 0) return;
      armedRef.current = true;
    }
    const now = Date.now();
    const last = reportRef.current;
    if (!force && now - last.wall < REPORT_INTERVAL) return;
    const watched = Math.min(20, Math.max(0, Math.round((now - last.wall) / 1000)));
    reportRef.current = { wall: now };
    void saveWatchProgress({
      vodId,
      sid,
      nid,
      positionSec: position,
      vodName: detail.vod_name,
      vodPic: detail.vod_pic,
    }).catch(() => undefined);
    if (watched > 0) void addViewSeconds(watched).catch(() => undefined);
  };

  // 离开页面补一次：浏览器不保证异步请求完成，失败就算了，下一集还会覆盖进度。
  const reportRefFn = useRef(report);
  useEffect(() => {
    reportRefFn.current = report;
  });
  useEffect(() => () => reportRefFn.current(timeRef.current, true), []);

  return { timeRef, report };
}

/** 同一次播放会话（同一影片+线路+集数）仅在真正起播时上报一次，避免暂停续播重复计数。 */
export function useReportVodPlay(vodId: number, sid: number, nid: number) {
  const reportedKeyRef = useRef('');
  return useCallback(() => {
    if (vodId <= 0) return;
    const key = `${vodId}-${sid}-${nid}`;
    if (reportedKeyRef.current === key) return;
    reportedKeyRef.current = key;
    void recordVodPlay(vodId).catch(() => undefined);
  }, [vodId, sid, nid]);
}

/** 参数校验：路由里的数字串统一在这里转，非法值回 0。 */
export function toId(raw: string | undefined): number {
  const value = Number(raw);
  return Number.isInteger(value) && value >= 0 ? value : 0;
}
