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
};

type PlayerProps = {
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
  onLimit: () => void;
  /** 签名地址过期（403/网络错误）：外部重取一次 playUrl。 */
  onExpired: () => void;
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
 * 父组件按 sid-nid 给本组件 key：换集/换线路重新挂载，签名地址刷新则保留播放进度。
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
  onLimit,
  onExpired,
}: PlayerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const playerRef = useRef<XgPlayer | null>(null);
  const callbacks = useRef({ onTime, onPause, onPlay, onLimit, onExpired, onController });
  const limitRef = useRef(limitSec);
  const appliedStart = useRef(false);
  const restoreRef = useRef(0);
  const [paused, setPaused] = useState(false);

  useEffect(() => {
    callbacks.current = { onTime, onPause, onPlay, onLimit, onExpired, onController };
  });
  useEffect(() => {
    limitRef.current = limitSec;
  }, [limitSec]);

  // 弹幕查询通常比播放地址晚回来：数据变化时刷新弹幕层，不重建播放器。
  useEffect(() => {
    getDanmu(playerRef.current)?.updateComments?.(toComments(danmaku), true);
  }, [danmaku]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container || !src) return;

    const player = new XgPlayer({
      el: container,
      url: src,
      poster: poster || '',
      width: '100%',
      height: '100%',
      fluid: false,
      fitVideoSize: 'fixWidth',
      videoFillMode: 'contain',
      autoplay: false,
      volume: 0.7,
      lang: 'zh-cn',
      playsinline: true,
      startTime: startAt > 0 ? startAt : 0,
      plugins: [HlsPlugin, Danmu],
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
      setPaused(false);
      callbacks.current.onPlay?.();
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
      if (player.currentTime > 0) restoreRef.current = player.currentTime;
      playerRef.current = null;
      player.destroy();
    };
  }, [src, poster, title, startAt]);

  return (
    <div className="relative size-full">
      <div ref={containerRef} className="watch-player size-full" aria-label={title} />
      {paused ? <PauseAd onClose={() => setPaused(false)} /> : null}
    </div>
  );
}
