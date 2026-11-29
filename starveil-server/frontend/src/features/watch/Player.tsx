import { useEffect, useRef, useState } from 'react';
import XgPlayer, { Danmu } from 'xgplayer';
import HlsPlugin from 'xgplayer-hls';
import { PauseAd } from '@/shared/ads/PauseAd';
import { WatchStandby, type WatchStandbyInfo, type WatchStandbyReason } from './WatchStandby';
import type { PlayLine } from '@/shared/api/types';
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
  /** 接入后台 `app_detail_autoplay`：开启则进页尝试起播，关闭则展示待播舞台。 */
  autoplay?: boolean;
  /** 正片待播态元数据：无海报展示；传入后禁止渲染 xgplayer 内置海报。 */
  standby?: WatchStandbyInfo;
  /** 弹幕输入框在工具栏：把发送能力交回页面。 */
  onController?: (controller: PlayerController) => void;
  onTime: (seconds: number) => void;
  onPause: (seconds: number) => void;
  onPlay?: () => void;
  onLimit: () => void;
  /** 签名地址过期（403/网络错误）：外部重取一次 playUrl。 */
  onExpired: () => void;
  /**
   * 多源同剧归并的自动换源：当前 src 播放失败时，按顺序找下一条 ready && !current
   * 的线路直接起播（url 已签名）。全部失败或没有 lines 时才调 onExpired。
   *
   * 切换后通过 onLineChange 通知外部更新路由/状态，保持当前 sid 与播放地址一致。
   */
  lines?: PlayLine[];
  onLineChange?: (line: PlayLine) => void;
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
 * 正片播放页专属播放器（XGPlayer + 官方 Danmu 插件）。
 *
 * 与首页预告小窗完全独立：
 * - 完整保留播放/暂停/进度条/音量/倍速/全屏/画中画等原生控制条组件；
 * - 容器节点的 `className` 保持静态不变，避免 React 重渲染清掉 xgplayer 挂载的 `.xgplayer` 样式类；
 * - 未自动起播或有声自动播被浏览器拦截时展示高定剧场待播态，而非内置封面海报。
 */
export function Player({
  src,
  poster,
  title,
  startAt,
  limitSec,
  danmaku,
  autoplay = true,
  standby,
  onController,
  onTime,
  onPause,
  onPlay,
  onLimit,
  onExpired,
  lines,
  onLineChange,
}: PlayerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const playerRef = useRef<XgPlayer | null>(null);
  const callbacks = useRef({ onTime, onPause, onPlay, onLimit, onExpired, onController });
  const limitRef = useRef(limitSec);
  const autoplayRef = useRef(autoplay);
  const standbyEnabledRef = useRef(Boolean(standby));
  const hasStartedRef = useRef(false);
  const userInitiatedRef = useRef(false);
  const appliedStart = useRef(false);
  const restoreRef = useRef(0);
  // 自动换源：记录已试过的 sid，避免同一线路反复重试
  const triedSidsRef = useRef<Set<number>>(new Set());
  const linesRef = useRef<PlayLine[]>([]);
  const onLineChangeRef = useRef(onLineChange);

  const [paused, setPaused] = useState(false);
  const [hasStarted, setHasStarted] = useState(false);
  const [standbyReason, setStandbyReason] = useState<WatchStandbyReason | null>(
    () => (standby && !autoplay ? 'manual' : null),
  );

  useEffect(() => {
    callbacks.current = { onTime, onPause, onPlay, onLimit, onExpired, onController };
    standbyEnabledRef.current = Boolean(standby);
    onLineChangeRef.current = onLineChange;
  });
  useEffect(() => {
    limitRef.current = limitSec;
  }, [limitSec]);
  useEffect(() => {
    linesRef.current = lines ?? [];
  }, [lines]);
  // src 变化时清空已试记录（新剧集/手动切线路）
  useEffect(() => {
    triedSidsRef.current = new Set();
  }, [src]);
  useEffect(() => {
    autoplayRef.current = autoplay;
    if (hasStartedRef.current || userInitiatedRef.current || !standbyEnabledRef.current) return;
    setStandbyReason(autoplay ? null : 'manual');
  }, [autoplay]);

  // 弹幕查询通常比播放地址晚回来：数据变化时刷新弹幕层，不重建播放器。
  useEffect(() => {
    getDanmu(playerRef.current)?.updateComments?.(toComments(danmaku), true);
  }, [danmaku]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container || !src) return;

    hasStartedRef.current = false;
    setHasStarted(false);
    setPaused(false);
    if (standbyEnabledRef.current) {
      setStandbyReason(autoplayRef.current || userInitiatedRef.current ? null : 'manual');
    }

    const plugins = src.includes('.m3u8') ? [HlsPlugin, Danmu] : [Danmu];
    const player = new XgPlayer({
      el: container,
      url: src,
      poster: standbyEnabledRef.current ? '' : poster || '',
      width: '100%',
      height: '100%',
      fluid: false,
      /*
       * 不要 fitVideoSize: 'fixWidth'。
       *
       * 它让 xgplayer 按"容器宽度 × 视频比例"自己算高度，并且只在初始化时算一次：
       * 页面里播放器外层是 aspect-video（高度由宽度决定），而 xgplayer 第一次测量时
       * 右栏还没占位、宽度只有 ~1085px，于是把自己定成 610px 高；布局稳定后外层是
       * 890px，播放器不再重算 —— 视频被裁成上面一条、下面空出一大片，控制条也跟着上移。
       *
       * 待播态之所以正常，是因为 .watch-standby 是 absolute inset-0，不看播放器尺寸。
       *
       * 现在让播放器老老实实 100%×100% 填满外层，画面比例交给 videoFillMode: contain
       * （黑边在容器内居中，而不是在容器里留一块空白）。
       */
      videoFillMode: 'contain',
      autoplay: autoplayRef.current,
      volume: 0.7,
      lang: 'zh-cn',
      playsinline: true,
      startTime: startAt > 0 ? startAt : 0,
      plugins,
      danmu: {
        comments: toComments(danmaku),
        defaultOpen: true,
        // 两个弹幕入口统一放到播放器外的工具栏，播放器控制条不再重复一套。
        closeDefaultBtn: true,
        panel: false,
        area: { start: 0, end: 0.8 },
        fontSize: 24,
        opacity: 1,
      },
    });
    playerRef.current = player;

    let blockedTimer: ReturnType<typeof setTimeout> | undefined;
    let autoStartDone = false;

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
      // 试看到点也会触发 pause，但此时父层要拉起付费墙，不能再叠一个暂停广告。
      if (limitRef.current > 0 && current >= limitRef.current) return;
      setPaused(true);
    });
    player.on('play', () => {
      if (blockedTimer) clearTimeout(blockedTimer);
      hasStartedRef.current = true;
      setHasStarted(true);
      setStandbyReason(null);
      setPaused(false);
      callbacks.current.onPlay?.();
    });
    player.on('seeking', () => {
      const limit = limitRef.current;
      if (limit > 0 && player.currentTime > limit) player.currentTime = Math.max(0, limit - 0.3);
    });
    player.on('error', () => {
      // 自动换源：当前线路出错时，从 lines[] 里挑下一条 ready 且没试过的线路起播。
      // 全部试过或没有可用线路才走 onExpired（让外部重取 playUrl 拿新签名地址）。
      const currentSid = linesRef.current.find((l) => l.current)?.sid;
      if (currentSid !== undefined) triedSidsRef.current.add(currentSid);

      const next = linesRef.current.find(
        (l) => l.status === 'ready' && !l.current && !triedSidsRef.current.has(l.sid),
      );
      if (next) {
        triedSidsRef.current.add(next.sid);
        // 把当前线路标记为非 current，下一条标为 current：保持 lines[] 内部一致
        linesRef.current = linesRef.current.map((l) => ({
          ...l,
          current: l.sid === next.sid,
        }));
        onLineChangeRef.current?.(next);
        // XGPlayer 换地址：switchURL 会保留播放位置（与剧集相同 nid）
        player.switchURL(next.url);
        return;
      }
      callbacks.current.onExpired();
    });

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
      if (autoStartDone || hasStartedRef.current) return;
      if (!autoplayRef.current && !userInitiatedRef.current) return;
      autoStartDone = true;
      const attempt = player.play?.();
      if (attempt && typeof attempt.catch === 'function') {
        attempt.catch(() => {
          if (!hasStartedRef.current && standbyEnabledRef.current) {
            userInitiatedRef.current = false;
            setStandbyReason('blocked');
          }
        });
      }
      if (standbyEnabledRef.current) {
        blockedTimer = setTimeout(() => {
          if (!hasStartedRef.current && autoplayRef.current && player.paused) {
            userInitiatedRef.current = false;
            setStandbyReason('blocked');
          }
        }, 280);
      }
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
    });

    return () => {
      if (blockedTimer) clearTimeout(blockedTimer);
      if (player.currentTime > 0) restoreRef.current = player.currentTime;
      playerRef.current = null;
      player.destroy();
    };
  }, [src, poster, title, startAt]);

  const handleStandbyPlay = () => {
    const player = playerRef.current;
    if (!player) return;
    userInitiatedRef.current = true;
    const attempt = player.play?.();
    if (attempt && typeof attempt.catch === 'function') {
      attempt.catch(() => {
        if (!hasStartedRef.current && standbyEnabledRef.current) {
          userInitiatedRef.current = false;
          setStandbyReason('blocked');
        }
      });
    }
  };

  const standbyVisible = Boolean(standby && standbyReason && !hasStarted);

  return (
    <div className={`relative size-full${standbyVisible ? ' is-standby' : ''}`}>
      {/* 注意：containerRef 的 className 必须保持静态，否则 React 重渲染会覆盖 xgplayer 运行时挂载的 .xgplayer 类导致控制条丢失 */}
      <div ref={containerRef} className="watch-player size-full" aria-label={title} />
      {standbyVisible && standby && standbyReason ? (
        <WatchStandby info={standby} reason={standbyReason} onPlay={handleStandbyPlay} />
      ) : null}
      {paused && hasStarted && !standbyVisible ? <PauseAd onClose={() => setPaused(false)} /> : null}
    </div>
  );
}
