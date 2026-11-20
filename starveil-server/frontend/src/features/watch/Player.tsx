import { useEffect, useRef } from 'react';
import type Hls from 'hls.js';

type PlayerProps = {
  src: string;
  poster: string;
  title: string;
  startAt: number;
  /** >0 表示试看：到点暂停并通知外面拉起解锁面板。 */
  limitSec: number;
  onTime: (seconds: number) => void;
  onPause: (seconds: number) => void;
  onLimit: () => void;
  /** 签名地址过期（403/网络错误）：外部重取一次 playUrl。 */
  onExpired: () => void;
};

/**
 * 播放内核：hls.js 播 m3u8，其余交给原生 video。
 *
 * 不自己画控制条：原生 controls 在移动端、全屏、键盘上都可用，
 * 自绘一套只会把音量、画中画、全屏的边界情况重新踩一遍。
 */
export function Player({ src, poster, title, startAt, limitSec, onTime, onPause, onLimit, onExpired }: PlayerProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const limitRef = useRef(limitSec);
  // 断点只在组件生命周期内应用一次：签名过期重取地址时不能再跳回起点。
  const initialAppliedRef = useRef(false);
  const restoreRef = useRef(0);
  const expiredRef = useRef(false);
  const callbacks = useRef({ onTime, onPause, onLimit, onExpired });

  useEffect(() => {
    callbacks.current = { onTime, onPause, onLimit, onExpired };
  });
  useEffect(() => {
    limitRef.current = limitSec;
  }, [limitSec]);

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !src) return;
    expiredRef.current = false;
    // 切签名地址（重取 playUrl）时保留当前位置，解锁后也能接着看。
    if (video.currentTime > 0) restoreRef.current = video.currentTime;

    let hls: Hls | null = null;
    let disposed = false;

    // hls.js 按需加载：只播 m3u8 时才拉这 200KB，mp4 直链不为它付首屏成本。
    if (src.includes('.m3u8')) {
      void import('hls.js')
        .then(({ default: HlsCtor }) => {
          if (disposed) return;
          if (!HlsCtor.isSupported()) {
            // Safari 原生支持 HLS，交给 video 自己。
            video.src = src;
            return;
          }
          hls = new HlsCtor({ enableWorker: true, lowLatencyMode: false });
          hls.loadSource(src);
          hls.attachMedia(video);
        })
        .catch(() => {
          if (!disposed) video.src = src;
        });
    } else {
      video.src = src;
    }

    return () => {
      disposed = true;
      hls?.destroy();
      video.removeAttribute('src');
      video.load();
    };
  }, [src]);

  const clampSeek = () => {
    const video = videoRef.current;
    const limit = limitRef.current;
    if (!video || limit <= 0) return;
    if (video.currentTime > limit) video.currentTime = Math.max(0, limit - 0.3);
  };

  const handleLoaded = () => {
    const video = videoRef.current;
    if (!video) return;
    const target = initialAppliedRef.current ? restoreRef.current : startAt;
    initialAppliedRef.current = true;
    restoreRef.current = 0;
    if (target > 0 && Number.isFinite(video.duration) && target < video.duration - 5) {
      video.currentTime = target;
    }
  };

  const handleTime = () => {
    const video = videoRef.current;
    if (!video) return;
    const limit = limitRef.current;
    if (limit > 0 && video.currentTime >= limit) {
      video.pause();
      video.currentTime = limit;
      callbacks.current.onLimit();
    }
    callbacks.current.onTime(video.currentTime);
  };

  const handleError = () => {
    // 试看到点、CDN 签名过期都会表现为 403；只重取一次，避免错误循环。
    if (expiredRef.current) return;
    expiredRef.current = true;
    callbacks.current.onExpired();
  };

  return (
    <video
      ref={videoRef}
      className="size-full bg-void"
      poster={poster || undefined}
      controls
      playsInline
      preload="metadata"
      aria-label={title}
      onLoadedMetadata={handleLoaded}
      onTimeUpdate={handleTime}
      onSeeking={clampSeek}
      onPause={() => callbacks.current.onPause(videoRef.current?.currentTime ?? 0)}
      onError={handleError}
    />
  );
}
