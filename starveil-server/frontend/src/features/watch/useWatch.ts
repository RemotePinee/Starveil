import { useQuery } from '@tanstack/react-query';
import { useSession } from '@/shared/api/auth';
import { fetchPlayInfo, fetchTrySee, fetchVodDetail, fetchWatchProgress, watchKeys } from '@/shared/api/play';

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
 * 只有同一线路、同一集才续播——换集还把上一集的位置套进来，
 * 用户会看到进度条从一半开始。
 */
export function useResumePoint(vodId: number, sid: number, nid: number): number {
  const session = useSession();
  const query = useQuery({
    queryKey: watchKeys.progress(vodId),
    queryFn: () => fetchWatchProgress(vodId),
    enabled: Boolean(session.data) && vodId > 0,
    retry: false,
    staleTime: 0,
  });
  const stored = query.data;
  if (!stored || stored.source_index !== sid || stored.episode_index !== nid) return 0;
  return stored.progress_sec > 0 ? stored.progress_sec : 0;
}

/** 参数校验：路由里的数字串统一在这里转，非法值回 0。 */
export function toId(raw: string | undefined): number {
  const value = Number(raw);
  return Number.isInteger(value) && value >= 0 ? value : 0;
}
