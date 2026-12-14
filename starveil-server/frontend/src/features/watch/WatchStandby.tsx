import { lazy, Suspense, useEffect, useState } from 'react';
import { Play } from '@phosphor-icons/react';
import '@/shared/styles/cinema-player-standby.css';

const LazyGrainGradient = lazy(() => import('./StandbyShader'));

export type WatchStandbyInfo = {
  title: string;
  kicker: string;
  meta: string[];
  resumeLabel?: string;
};

export type WatchStandbyReason = 'manual' | 'blocked';

type Props = {
  info: WatchStandbyInfo;
  reason: WatchStandbyReason;
  onPlay: () => void;
};

type ShaderPalette = {
  colors: string[];
  back: string;
  reduced: boolean;
};

function readStandbyPalette(): ShaderPalette | null {
  if (typeof window === 'undefined') return null;
  const styles = getComputedStyle(document.documentElement);
  const colors = ['--sf-standby-1', '--sf-standby-2', '--sf-standby-3', '--sf-standby-4']
    .map((key) => styles.getPropertyValue(key).trim())
    .filter(Boolean);
  const back = styles.getPropertyValue('--sf-standby-back').trim();
  if (colors.length === 0 || !back) return null;
  const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
  return { colors, back, reduced };
}

function supportsWebGL(): boolean {
  try {
    const canvas = document.createElement('canvas');
    return Boolean(canvas.getContext('webgl2') || canvas.getContext('webgl'));
  } catch {
    return false;
  }
}

/**
 * 播放页专用剧场待播态：完全独立于首页预告，无海报裁切、无边框胶囊堆叠。
 *
 * 以深邃暗场胶片流光（GrainGradient）托住克制的光学起播球与片名排印，
 * 点击任意位置或按 Space 即刻起播。
 */
export function WatchStandby({ info, reason, onPlay }: Props) {
  const [shader, setShader] = useState<ShaderPalette | null>(null);

  useEffect(() => {
    if (!supportsWebGL()) return;
    setShader(readStandbyPalette());
  }, []);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.code !== 'Space' || event.repeat || event.metaKey || event.ctrlKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      if (target?.closest('input, textarea, select, [contenteditable="true"], a, button:not(.watch-standby)')) {
        return;
      }
      event.preventDefault();
      onPlay();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onPlay]);

  return (
    <button
      type="button"
      className="watch-standby"
      data-standby-reason={reason}
      onClick={onPlay}
      aria-label={`播放 ${info.title}${info.kicker ? ` ${info.kicker}` : ''}`}
    >
      <span className="watch-standby__backdrop" aria-hidden>
        {shader ? (
          <Suspense fallback={null}>
            <LazyGrainGradient
              className="watch-standby__shader"
              colors={shader.colors}
              colorBack={shader.back}
              softness={1}
              intensity={0.55}
              noise={0.32}
              shape="corners"
              speed={shader.reduced ? 0 : 0.22}
            />
          </Suspense>
        ) : null}
        <span className="watch-standby__vignette" />
        <span className="watch-standby__flare" />
      </span>

      <span className="watch-standby__center">
        <span className="watch-standby__play" aria-hidden>
          <Play className="watch-standby__play-icon" size={22} weight="fill" />
        </span>

        <span className="watch-standby__meta">{info.kicker}</span>
        <span className="watch-standby__title">{info.title}</span>

        {info.resumeLabel ? (
          <span className="watch-standby__resume">
            <Play size={10} weight="fill" aria-hidden />
            <span>继续观看 · {info.resumeLabel}</span>
          </span>
        ) : reason === 'blocked' ? (
          <span className="watch-standby__cue">点击画面开启有声播放</span>
        ) : null}
      </span>
    </button>
  );
}
