import { useEffect, useRef, useState } from 'react';
import XgPlayer, { Danmu } from 'xgplayer';
import HlsPlugin from 'xgplayer-hls';
import { PauseAd } from '@/shared/ads/PauseAd';
import 'xgplayer/dist/index.min.css';
import 'xgplayer/es/plugins/danmu/index.css';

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
  /**
   * 精简控制条（hideControls）时外面自己画的一条：
   * 播/暂停、播放、拖进度、静音、读当前进度。正剧页不用这些，控制条还是播放器自带。
   */
  play?: () => void;
  pause?: () => void;
  toggle?: () => void;
  seek?: (seconds: number) => void;
  setMuted?: (muted: boolean) => void;
  state?: () => { time: number; duration: number; paused: boolean; muted: boolean };
};

export type PlayerProps = {
  src: string;
  poster: string;
  title: string;
  startAt: number;
  /** >0 表示试看：到点暂停并通知外面拉起解锁面板。 */
  limitSec: number;
  /** 已审核通过的弹幕；由 XGPlayer 自带 Danmu 插件渲染。 */
  danmaku: PlayerDanmaku[];
  /** 弹幕输入框在工具栏：把发送能力交回页面。 */
  onController?: (controller: PlayerController) => void;
  onTime: (seconds: number) => void;
  onPause: (seconds: number) => void;
  onPlay?: () => void;
  onEnded?: () => void;
  onLimit: () => void;
  /** 签名地址过期（403/网络错误）：外部重取一次 playUrl。 */
  onExpired: () => void;
  /**
   * 自动开始播放。预告板块用得到：它没有"点开播放"这一步，进页面就该动。
   *
   * 浏览器只允许**静音**自动播，所以调用方要同时传 muted，否则 play() 会被拒绝、
   * 表现为"点了没反应"。
   */
  autoplay?: boolean;
  /** 初始静音。自动播放时必传，用户后续可以在控制条里调音量。 */
  muted?: boolean;
  /** 精简控制条：只留播放/暂停、进度、音量（预告位用）。 */
  minimal?: boolean;
  /**
   * 关掉播放器自带控制条，由调用方自己画（预告位：图标要压在进度条两边）。
   * 正剧页不传，保持原样。
   */
  hideControls?: boolean;
  /** 预告位等非正片场景关闭暂停广告，避免暂停时小框被广告遮满。 */
  disablePauseAd?: boolean;
  /** 不加载弹幕插件（首页预告片不需要弹幕层）。 */
  disableDanmu?: boolean;
};

type DanmuApi = {
  updateComments?: (comments: unknown[], clear?: boolean) => void;
  sendComment?: (comment: unknown) => void;
  isOpen?: boolean;
  start?: () => void;
  stop?: () => void;
  setArea?: (area: { start: number; end: number }) => void;
  setOpacity?: (opacity: number) => void;
  setAllDuration?: (mode: string, duration: number) => void;
  hideMode?: (mode: string) => void;
  showMode?: (mode: string) => void;
};

/** XGPlayer 的 danmu 插件在运行时挂到实例上，官方类型没有声明。 */
function getDanmu(player: XgPlayer | null): DanmuApi | undefined {
  return (player as (XgPlayer & { danmu?: DanmuApi }) | null)?.danmu;
}

/** 后端弹幕 → XGPlayer danmu.js 的评论格式。 */
function toComments(list: PlayerDanmaku[]) {
  return list.map((item, index) => ({
    id: `${index}-${item.time}`,
    start: Math.max(0, Math.round(item.time * 1000)),
    txt: item.text,
    mode: item.mode === 1 ? 'top' : item.mode === 2 ? 'bottom' : 'scroll',
    style: item.color ? { color: item.color } : undefined,
  }));
}

/**
 * 播放内核：XGPlayer + 官方 Danmu 插件。
 *
 * 选择与参考站一致的 XGPlayer：
 * - 自带播放/音量/进度/倍速/全屏/画中画/截图/移动端手势；
 * - 自带 Danmu 插件负责弹幕层与开关面板；
 * - m3u8 通过 xgplayer-hls 接入。
 *
 * 放在 shared/player 供正片页与首页预告模块共用，避免 feature 之间越界依赖。
 */
export function Player({
  src,
  poster,
  title,
  startAt,
  limitSec,
  danmaku,
  onController,
  onTime,
  onPause,
  onPlay,
  onEnded,
  onLimit,
  onExpired,
  autoplay = false,
  muted = false,
  minimal = false,
  hideControls = false,
  disablePauseAd = false,
  disableDanmu = false,
}: PlayerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const playerRef = useRef<XgPlayer | null>(null);
  const callbacks = useRef({ onTime, onPause, onPlay, onEnded, onLimit, onExpired, onController });
  const limitRef = useRef(limitSec);
  const autoplayRef = useRef(autoplay);
  const mutedRef = useRef(muted);
  const appliedStart = useRef(false);
  const restoreRef = useRef(0);
  const [paused, setPaused] = useState(false);

  useEffect(() => {
    callbacks.current = { onTime, onPause, onPlay, onEnded, onLimit, onExpired, onController };
  });
  useEffect(() => {
    limitRef.current = limitSec;
  }, [limitSec]);
  useEffect(() => {
    autoplayRef.current = autoplay;
  }, [autoplay]);
  useEffect(() => {
    mutedRef.current = muted;
    const player = playerRef.current;
    if (!player) return;
    player.muted = muted;
    player.volume = muted ? 0 : 0.7;
  }, [muted]);

  // 弹幕查询通常比播放地址晚回来：数据变化时刷新弹幕层，不重建播放器。
  useEffect(() => {
    if (disableDanmu) return;
    getDanmu(playerRef.current)?.updateComments?.(toComments(danmaku), true);
  }, [danmaku, disableDanmu]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container || !src) return;

    const plugins = src.includes('.m3u8')
      ? disableDanmu
        ? [HlsPlugin]
        : [HlsPlugin, Danmu]
      : disableDanmu
        ? []
        : [Danmu];

    const player = new XgPlayer({
      el: container,
      url: src,
      poster: poster || '',
      width: '100%',
      height: '100%',
      fluid: false,
      fitVideoSize: 'fixWidth',
      videoFillMode: 'contain',
      controls: !hideControls,
      autoplay,
      muted: mutedRef.current,
      // 静音自动播靠 volume=0 兜底：xgplayer 的 muted 配置在部分版本里
      // 只设了标签属性、没进音频插件，结果仍是"有声音 → 被浏览器拦掉自动播"。
      volume: mutedRef.current ? 0 : 0.7,
      lang: 'zh-cn',
      playsinline: true,
      startTime: startAt > 0 ? startAt : 0,
      /*
       * hls 插件只给 .m3u8 挂：mp4 直链也走它会在内部
       * `new URL(...)` 时抛 "Invalid URL"（控制台能看到），表现为一直转圈。
       */
      plugins,
      ignores: minimal
        ? [
            'fullscreen',
            'cssfullscreen',
            'playbackrate',
            'definition',
            'screenshot',
            'download',
            'pip',
            'miniscreen',
            'keyboard',
            'time',
            'playnext',
          ]
        : [],
      ...(disableDanmu
        ? {}
        : {
            danmu: {
              comments: toComments(danmaku),
              defaultOpen: true,
              closeDefaultBtn: true,
              panel: false,
              area: { start: 0, end: 0.8 },
              fontSize: 24,
              opacity: 1,
            },
          }),
    });
    playerRef.current = player;

    player.on('timeupdate', () => {
      const current = player.currentTime;
      const limit = limitRef.current;
      if (limit > 0 && current >= limit) {
        player.pause();
        player.currentTime = limit;
        callbacks.current.onLimit();
      }
      callbacks.current.onTime(current);
    });
    player.on('pause', () => {
      const current = player.currentTime;
      callbacks.current.onPause(current);
      if (limitRef.current > 0 && current >= limitRef.current) return;
      setPaused(true);
    });
    player.on('play', () => {
      setPaused(false);
      callbacks.current.onPlay?.();
    });
    player.on('ended', () => {
      callbacks.current.onEnded?.();
    });
    player.on('seeking', () => {
      const limit = limitRef.current;
      if (limit > 0 && player.currentTime > limit) player.currentTime = Math.max(0, limit - 0.3);
    });
    player.on('error', () => callbacks.current.onExpired());

    const applyStart = () => {
      if (appliedStart.current) return;
      appliedStart.current = true;
      const target = restoreRef.current > 0 ? restoreRef.current : startAt;
      restoreRef.current = 0;
      if (target > 0 && Number.isFinite(player.duration) && target < player.duration - 5) {
        player.currentTime = target;
      }
    };
    player.on('loadedmetadata', applyStart);
    player.on('canplay', applyStart);

    const autoStart = () => {
      if (!autoplayRef.current) return;
      if (mutedRef.current) player.volume = 0;
      void player.play?.();
    };
    player.on('canplay', autoStart);

    callbacks.current.onController?.({
      sendDanmaku: (text, mode, color) => {
        getDanmu(player)?.sendComment?.({
          id: `local-${Date.now()}`,
          start: Math.round(player.currentTime * 1000),
          txt: text,
          mode: mode === 1 ? 'top' : mode === 2 ? 'bottom' : 'scroll',
          style: color ? { color } : undefined,
        });
      },
      toggleDanmaku: () => {
        const danmu = getDanmu(player);
        if (danmu?.isOpen) danmu.stop?.();
        else danmu?.start?.();
      },
      setDanmakuOpacity: (opacity) => getDanmu(player)?.setOpacity?.(opacity),
      setDanmakuArea: (area) => getDanmu(player)?.setArea?.(area),
      setDanmakuSpeed: (duration) => {
        const danmu = getDanmu(player);
        danmu?.setAllDuration?.('scroll', duration);
        danmu?.setAllDuration?.('top', duration);
        danmu?.setAllDuration?.('bottom', duration);
      },
      setDanmakuMask: (mode, hidden) => {
        const danmu = getDanmu(player);
        if (hidden) danmu?.hideMode?.(mode);
        else danmu?.showMode?.(mode);
      },
      play: () => {
        if (player.muted) player.volume = 0;
        void player.play?.();
      },
      pause: () => {
        player.pause?.();
      },
      toggle: () => {
        if (player.paused) void player.play?.();
        else player.pause?.();
      },
      seek: (seconds) => {
        const total = Number(player.duration) || 0;
        const next = Math.max(0, Math.min(seconds, total || seconds));
        if (next >= 0) player.currentTime = next;
      },
      setMuted: (next) => {
        player.muted = next;
        player.volume = next ? 0 : 0.7;
      },
      state: () => ({
        time: Number(player.currentTime) || 0,
        duration: Number(player.duration) || 0,
        paused: Boolean(player.paused),
        muted: Boolean(player.muted) || Number(player.volume) === 0,
      }),
    });

    return () => {
      if (player.currentTime > 0) restoreRef.current = player.currentTime;
      appliedStart.current = false;
      playerRef.current = null;
      player.destroy();
    };
  }, [src, poster, title, startAt, minimal, hideControls, disableDanmu]);

  return (
    <div className="relative size-full">
      <div ref={containerRef} className="watch-player size-full" aria-label={title} />
      {paused && !disablePauseAd ? <PauseAd onClose={() => setPaused(false)} /> : null}
    </div>
  );
}
