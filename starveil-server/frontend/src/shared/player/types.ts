import type { PlayLine } from '@/shared/api/types';

export type PlayerDanmaku = {
  text: string;
  time: number;
  mode: 0 | 1 | 2;
  color?: string;
};

export type PlayerController = {
  sendDanmaku: (text: string, mode: 0 | 1 | 2, color?: string) => void;
  toggleDanmaku: () => void;
  setDanmakuOpacity: (opacity: number) => void;
  setDanmakuArea: (area: { start: number; end: number }) => void;
  setDanmakuSpeed: (duration: number) => void;
  setDanmakuMask: (mode: 'top' | 'scroll' | 'bottom', hidden: boolean) => void;
  play?: () => Promise<void> | void;
  pause?: () => void;
  toggle?: () => void;
  seek?: (seconds: number) => void;
  setMuted?: (muted: boolean) => void;
  switchUrl?: (url: string) => void;
  state?: () => { time: number; duration: number; paused: boolean; muted: boolean };
};

export type CorePlayerProps = {
  src: string;
  poster: string;
  title: string;
  startAt: number;
  /** >0 表示试看：到点暂停并通知外面拉起解锁面板。 */
  limitSec: number;
  /** 已审核通过的弹幕；由 XGPlayer 自带 Danmu 插件渲染。 */
  danmaku: PlayerDanmaku[];
  onController?: (controller: PlayerController) => void;
  onTime: (seconds: number) => void;
  onPause: (seconds: number) => void;
  onPlay?: () => void;
  onEnded?: () => void;
  onLimit: () => void;
  /** 播放失败或签名过期：由外部决定换源或重取地址。 */
  onExpired: () => void;
  autoplay?: boolean;
  muted?: boolean;
  minimal?: boolean;
  hideControls?: boolean;
  disablePauseAd?: boolean;
  disableDanmu?: boolean;
  /** 直播流模式：隐藏总时长/进度拖拽，走 HLS 实时流。 */
  isLive?: boolean;
  /** 自动播放被浏览器策略拦截时的回调（用于正片待播态提示）。 */
  onAutoplayBlocked?: () => void;
  /** 由外部待播态控制封面：禁用 xgplayer 内置海报与暂停广告叠层。 */
  suppressPoster?: boolean;
  /** 可选：兼容旧调用方的线路信息。 */
  lines?: PlayLine[];
  onLineChange?: (line: PlayLine) => void;
};

/** 判定流地址是否为 HLS（忽略大小写并兼容 query/hash）。 */
export function isHlsUrl(url: string): boolean {
  if (!url) return false;
  return /\.m3u8(?:$|[?#])/i.test(url) || /[?&](?:format|type)=m3u8\b/i.test(url);
}

/** 轻量弹幕集合签名，避免查询刷新返回等价数组时重复清空弹幕层。 */
export function danmakuSignature(list: readonly PlayerDanmaku[]): string {
  if (list.length === 0) return '0';
  const first = list[0]!;
  const last = list[list.length - 1]!;
  return `${list.length}:${first.time}:${first.text}:${last.time}:${last.text}`;
}

type ErrorLike = {
  fatal?: unknown;
  originError?: { fatal?: unknown };
  mediaError?: unknown;
};

/**
 * 区分 xgplayer-hls 的非致命分片波动与真正的致命播放失败：
 * 浏览器切到后台标签页时定时器/网络限流常会触发一次 `fatal: false` 分片错误，
 * 此时缓冲区仍有余量且内核会自行重试，绝不能误判成源失效去重建播放器。
 */
export function isFatalPlayerError(err: unknown, hasMediaError: boolean): boolean {
  if (hasMediaError) return true;
  if (!err || typeof err !== 'object') return true;
  const record = err as ErrorLike;
  if (record.mediaError) return true;
  if (record.fatal === false || record.originError?.fatal === false) return false;
  return true;
}

/** 切回前台标签页时判定是否被浏览器意外重置回了片头。 */
export function shouldRestoreHiddenTime(savedTime: number, currentTime: number): boolean {
  if (!Number.isFinite(savedTime) || savedTime <= 3) return false;
  if (!Number.isFinite(currentTime)) return true;
  return currentTime < 2 && savedTime - currentTime > 3;
}
