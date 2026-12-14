import { useCallback, useEffect, useRef, useState } from 'react';
import { Player as CorePlayer } from '@/shared/player/Player';
import type { PlayerController, PlayerDanmaku } from '@/shared/player/types';
import { WatchStandby, type WatchStandbyInfo, type WatchStandbyReason } from './WatchStandby';

export type { PlayerController, PlayerDanmaku } from '@/shared/player/types';

export type WatchPlayerProps = {
  src: string;
  poster: string;
  title: string;
  startAt: number;
  limitSec: number;
  danmaku: PlayerDanmaku[];
  autoplay?: boolean;
  standby?: WatchStandbyInfo;
  onController?: (controller: PlayerController) => void;
  onTime: (seconds: number) => void;
  onPause: (seconds: number) => void;
  onPlay?: () => void;
  onEnded?: () => void;
  onLimit: () => void;
  onExpired: () => void;
};

/**
 * 正片播放页薄封装：复用统一 `shared/player/Player` 内核，并叠加剧场待播态（WatchStandby）。
 * 自动换源与重试上限由上层 WatchPage 统一托管，避免组件重载丢失失败线路集合。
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
  onEnded,
  onLimit,
  onExpired,
}: WatchPlayerProps) {
  const controllerRef = useRef<PlayerController | null>(null);
  const hasStartedRef = useRef(false);
  const userInitiatedRef = useRef(false);
  const [hasStarted, setHasStarted] = useState(false);
  const [standbyReason, setStandbyReason] = useState<WatchStandbyReason | null>(
    () => (standby && !autoplay ? 'manual' : null),
  );

  const standbyEnabled = Boolean(standby);

  useEffect(() => {
    hasStartedRef.current = false;
    setHasStarted(false);
    if (standbyEnabled) {
      setStandbyReason(autoplay || userInitiatedRef.current ? null : 'manual');
    } else {
      setStandbyReason(null);
    }
  }, [src, standbyEnabled, autoplay]);

  const handleController = useCallback(
    (controller: PlayerController) => {
      controllerRef.current = controller;
      onController?.(controller);
    },
    [onController],
  );

  const handlePlay = useCallback(() => {
    hasStartedRef.current = true;
    setHasStarted(true);
    setStandbyReason(null);
    onPlay?.();
  }, [onPlay]);

  const handleAutoplayBlocked = useCallback(() => {
    if (hasStartedRef.current || !standbyEnabled) return;
    userInitiatedRef.current = false;
    setStandbyReason('blocked');
  }, [standbyEnabled]);

  const handleStandbyPlay = useCallback(() => {
    userInitiatedRef.current = true;
    const attempt = controllerRef.current?.play?.();
    if (attempt && typeof (attempt as Promise<void>).catch === 'function') {
      (attempt as Promise<void>).catch(() => {
        if (!hasStartedRef.current && standbyEnabled) {
          userInitiatedRef.current = false;
          setStandbyReason('blocked');
        }
      });
    }
  }, [standbyEnabled]);

  const standbyVisible = Boolean(standby && standbyReason && !hasStarted);

  return (
    <div className={`relative size-full${standbyVisible ? ' is-standby' : ''}`}>
      <CorePlayer
        src={src}
        poster={poster}
        title={title}
        startAt={startAt}
        limitSec={limitSec}
        danmaku={danmaku}
        autoplay={autoplay}
        suppressPoster={standbyEnabled}
        disablePauseAd={standbyVisible}
        onController={handleController}
        onTime={onTime}
        onPause={onPause}
        onPlay={handlePlay}
        onEnded={onEnded}
        onLimit={onLimit}
        onExpired={onExpired}
        onAutoplayBlocked={standbyEnabled ? handleAutoplayBlocked : undefined}
      />
      {standbyVisible && standby && standbyReason ? (
        <WatchStandby info={standby} reason={standbyReason} onPlay={handleStandbyPlay} />
      ) : null}
    </div>
  );
}
