import { useEffect, useRef, useState } from 'react';
import XgPlayer, { Danmu } from 'xgplayer';
import HlsPlugin from 'xgplayer-hls';
import { PauseAd } from '@/shared/ads/PauseAd';
import { createController, getDanmu, toComments } from './controller';
import {
  danmakuSignature,
  isFatalPlayerError,
  isHlsUrl,
  shouldRestoreHiddenTime,
  type CorePlayerProps,
} from './types';
import 'xgplayer/dist/index.min.css';
import 'xgplayer/es/plugins/danmu/index.css';

export type { CorePlayerProps as PlayerProps, PlayerController, PlayerDanmaku } from './types';

/**
 * 统一播放内核（XGPlayer + 官方 HLS/Danmu 插件），供正片、预告与直播复用。
 *
 * 工程关键不变量：
 * 1. `startAt` / `poster` / `title` / `danmaku` 变化不重建实例：异步断点到达时平滑 seek，
 *    弹幕按签名 diff 仅在内容真的变化时更新；
 * 2. 持续追踪 `lastTimeRef` 并监听 `visibilitychange`：切后台标签页再切回时过滤非致命
 *    HLS 分片波动、防止 `canplay` 回跳旧断点，若浏览器/MSE 意外归零则自动恢复至离开时的秒数；
 * 3. `containerRef` 的 `className` 保持静态，防止 React 重渲染擦掉 xgplayer 挂载的 `.xgplayer`。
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
  onAutoplayBlocked,
  autoplay = false,
  muted = false,
  minimal = false,
  hideControls = false,
  disablePauseAd = false,
  disableDanmu = false,
  isLive = false,
  suppressPoster = false,
}: CorePlayerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const playerRef = useRef<XgPlayer | null>(null);
  const callbacks = useRef({
    onTime,
    onPause,
    onPlay,
    onEnded,
    onLimit,
    onExpired,
    onController,
    onAutoplayBlocked,
  });
  const limitRef = useRef(limitSec);
  const autoplayRef = useRef(autoplay);
  const mutedRef = useRef(muted);
  const startAtRef = useRef(startAt);
  const posterRef = useRef(poster);
  const danmakuRef = useRef(danmaku);
  const appliedStart = useRef(false);
  const hasStartedRef = useRef(false);
  const lastTimeRef = useRef(0);
  const restoreRef = useRef(0);
  const lastDanmuSigRef = useRef('');

  const [paused, setPaused] = useState(false);
  const [hasStarted, setHasStarted] = useState(false);

  const effectiveDisableDanmu = disableDanmu || isLive;
  const effectiveDisablePauseAd = disablePauseAd || isLive;

  useEffect(() => {
    callbacks.current = {
      onTime,
      onPause,
      onPlay,
      onEnded,
      onLimit,
      onExpired,
      onController,
      onAutoplayBlocked,
    };
    posterRef.current = poster;
    danmakuRef.current = danmaku;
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

  // 断点异步返回：不重建播放器，仅在尚未应用断点且仍处于片头窗口时平滑跳转。
  useEffect(() => {
    startAtRef.current = startAt;
    const player = playerRef.current;
    if (!player || isLive || appliedStart.current || startAt <= 0) return;
    if (lastTimeRef.current >= 3 || player.currentTime >= 3) {
      appliedStart.current = true;
      return;
    }
    if (Number.isFinite(player.duration) && startAt < player.duration - 5) {
      appliedStart.current = true;
      player.currentTime = startAt;
    }
  }, [startAt, isLive]);

  // 仅当弹幕内容签名真正变化时刷新弹幕层，避免查询轮询/重渲染清空在飞弹幕。
  useEffect(() => {
    if (effectiveDisableDanmu) return;
    const sig = danmakuSignature(danmaku);
    if (sig === lastDanmuSigRef.current) return;
    lastDanmuSigRef.current = sig;
    getDanmu(playerRef.current)?.updateComments?.(toComments(danmaku), true);
  }, [danmaku, effectiveDisableDanmu]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container || !src) return;

    appliedStart.current = false;
    hasStartedRef.current = false;
    lastTimeRef.current = 0;
    setHasStarted(false);
    setPaused(false);

    const hls = isHlsUrl(src);
    const plugins = [
      ...(hls ? [HlsPlugin] : []),
      ...(effectiveDisableDanmu ? [] : [Danmu]),
    ];
    const initialDanmu = effectiveDisableDanmu ? [] : danmakuRef.current;
    lastDanmuSigRef.current = effectiveDisableDanmu ? '' : danmakuSignature(initialDanmu);

    const initialStart = !isLive && (restoreRef.current > 0 || startAtRef.current > 0)
      ? (restoreRef.current > 0 ? restoreRef.current : startAtRef.current)
      : 0;

    const player = new XgPlayer({
      el: container,
      url: src,
      poster: suppressPoster ? '' : posterRef.current || '',
      width: '100%',
      height: '100%',
      fluid: false,
      videoFillMode: 'contain',
      controls: !hideControls,
      isLive,
      autoplay: autoplayRef.current,
      muted: mutedRef.current,
      volume: mutedRef.current ? 0 : 0.7,
      lang: 'zh-cn',
      playsinline: true,
      startTime: initialStart,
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
      ...(effectiveDisableDanmu
        ? {}
        : {
            danmu: {
              comments: toComments(initialDanmu),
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

    let blockedTimer: ReturnType<typeof setTimeout> | undefined;
    let visibilityTimer: ReturnType<typeof setTimeout> | undefined;
    let autoStartDone = false;
    let hiddenSnapshot: { time: number; wasPlaying: boolean } | null = null;

    const recordTime = (seconds: number) => {
      if (!isLive && Number.isFinite(seconds) && seconds > 0.5) {
        lastTimeRef.current = seconds;
        if (seconds >= 3) appliedStart.current = true;
      }
    };

    const restoreAfterVisible = () => {
      const snap = hiddenSnapshot;
      if (!snap || isLive) return;
      const cur = Number(player.currentTime);
      if (shouldRestoreHiddenTime(snap.time, cur)) {
        appliedStart.current = true;
        player.currentTime = snap.time;
        if (snap.wasPlaying && player.paused) {
          void player.play?.()?.catch?.(() => undefined);
        }
      }
    };

    const onVisibilityChange = () => {
      if (isLive) return;
      if (document.visibilityState === 'hidden') {
        const cur = Number(player.currentTime) || 0;
        const best = cur > 0.5 ? cur : lastTimeRef.current;
        if (best > 0.5) {
          hiddenSnapshot = { time: best, wasPlaying: !player.paused };
        }
        return;
      }
      if (document.visibilityState === 'visible' && hiddenSnapshot) {
        restoreAfterVisible();
        if (visibilityTimer) clearTimeout(visibilityTimer);
        visibilityTimer = setTimeout(() => {
          restoreAfterVisible();
          hiddenSnapshot = null;
        }, 300);
      }
    };
    document.addEventListener('visibilitychange', onVisibilityChange);

    player.on('timeupdate', () => {
      const current = player.currentTime;
      recordTime(current);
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
      recordTime(current);
      callbacks.current.onPause(current);
      if (limitRef.current > 0 && current >= limitRef.current) return;
      setPaused(true);
    });
    player.on('play', () => {
      if (blockedTimer) clearTimeout(blockedTimer);
      hasStartedRef.current = true;
      setHasStarted(true);
      setPaused(false);
      callbacks.current.onPlay?.();
    });
    player.on('ended', () => {
      lastTimeRef.current = 0;
      restoreRef.current = 0;
      callbacks.current.onEnded?.();
    });
    player.on('seeking', () => {
      const limit = limitRef.current;
      if (limit > 0 && player.currentTime > limit) player.currentTime = Math.max(0, limit - 0.3);
      if (!isLive && Number.isFinite(player.currentTime) && player.currentTime >= 0) {
        lastTimeRef.current = player.currentTime;
      }
    });
    player.on('error', (err: unknown) => {
      const mediaErr = Boolean((player as XgPlayer & { media?: HTMLMediaElement }).media?.error);
      if (!isFatalPlayerError(err, mediaErr)) return;
      if (!isLive) {
        const cur = Number(player.currentTime) || 0;
        const best = cur > 0.5 ? cur : lastTimeRef.current;
        if (best > 0) restoreRef.current = best;
      }
      callbacks.current.onExpired();
    });

    const applyStart = () => {
      if (isLive || appliedStart.current) return;
      const isRestore = restoreRef.current > 0;
      const target = isRestore ? restoreRef.current : startAtRef.current;
      if (target <= 0) return;
      if (!isRestore && (lastTimeRef.current >= 3 || player.currentTime >= 3)) {
        appliedStart.current = true;
        return;
      }
      if (Number.isFinite(player.duration) && target < player.duration - 5) {
        appliedStart.current = true;
        restoreRef.current = 0;
        if (Math.abs(player.currentTime - target) > 1.5) {
          player.currentTime = target;
        }
      }
    };
    player.on('loadedmetadata', applyStart);
    player.on('canplay', applyStart);

    const autoStart = () => {
      if (autoStartDone || hasStartedRef.current || !autoplayRef.current) return;
      autoStartDone = true;
      if (mutedRef.current) player.volume = 0;
      const attempt = player.play?.();
      if (attempt && typeof attempt.catch === 'function') {
        attempt.catch(() => {
          if (!hasStartedRef.current) callbacks.current.onAutoplayBlocked?.();
        });
      }
      if (callbacks.current.onAutoplayBlocked) {
        blockedTimer = setTimeout(() => {
          if (!hasStartedRef.current && autoplayRef.current && player.paused) {
            callbacks.current.onAutoplayBlocked?.();
          }
        }, 280);
      }
    };
    player.on('canplay', autoStart);

    callbacks.current.onController?.(createController(player));

    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      if (blockedTimer) clearTimeout(blockedTimer);
      if (visibilityTimer) clearTimeout(visibilityTimer);
      if (!isLive) {
        const cur = Number(player.currentTime) || 0;
        const best = cur > 0.5 ? cur : lastTimeRef.current;
        if (best > 0) restoreRef.current = best;
      }
      appliedStart.current = false;
      playerRef.current = null;
      player.destroy();
    };
  }, [src, minimal, hideControls, effectiveDisableDanmu, isLive, suppressPoster]);

  return (
    <div className="relative size-full">
      <div ref={containerRef} className="watch-player size-full" aria-label={title} />
      {paused && hasStarted && !effectiveDisablePauseAd ? <PauseAd onClose={() => setPaused(false)} /> : null}
    </div>
  );
}
