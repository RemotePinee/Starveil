import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { ArrowClockwise, Pause, Play, SpeakerHigh, SpeakerSlash } from '@phosphor-icons/react';
import type { VodItem } from '@/shared/api/types';
import { API_BASE } from '@/shared/api/client';
import type { PlayerController, PlayerDanmaku } from '@/shared/player/types';
import './trailer-mini.css';

const LazyPlayer = lazy(() =>
  import('@/shared/player/Player').then((m) => ({ default: m.Player })),
);

const NO_DANMAKU: PlayerDanmaku[] = [];

/** 预告流走同源代理：源站外链缺乏 CORS 头，直连会被浏览器拦截。 */
const streamURL = (vodId: number) => `${API_BASE}v1.vod/trailerStream?vod_id=${vodId}`;

type Props = {
  vod: VodItem;
  poster: string;
  /** crs：透明主视觉模式 1:1 复刻参考站白色进度条；accent：不透明影院台使用主题强调色。 */
  barVariant: 'crs' | 'accent';
  /** 与右侧信息栏共享静音状态时从外部传入，不传则内部自管。 */
  muted?: boolean;
  onMutedChange?: (muted: boolean) => void;
  onEnded?: () => void;
};

/**
 * 首页预告片精简播放器。
 *
 * 复刻参考站 `.mini-video-player` 的交互细节：
 * - 静音自动播，点击画面随时播/停；
 * - 鼠标悬停/暂停/拖动进度时显出单行控制条（播停 + 细线进度 + 音量），静止后自动隐去；
 * - 源站超时或出错时显示封面底图与「刷新重试 + 看正片详情」，不再一直转圈。
 */
export function TrailerMiniPlayer({
  vod,
  poster,
  barVariant,
  muted: controlledMuted,
  onMutedChange,
  onEnded,
}: Props) {
  const rootRef = useRef<HTMLDivElement>(null);
  const controller = useRef<PlayerController | null>(null);
  const idleTimer = useRef<number | null>(null);
  const inViewRef = useRef(false);
  const userPausedRef = useRef(false);

  const [inView, setInView] = useState(false);
  const [activated, setActivated] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [innerMuted, setInnerMuted] = useState(true);
  const [progress, setProgress] = useState({ time: 0, total: 0 });
  const [alive, setAlive] = useState(false);
  const [failed, setFailed] = useState(false);
  const [retrySeed, setRetrySeed] = useState(0);
  const [controlsShown, setControlsShown] = useState(false);
  const [scrubbing, setScrubbing] = useState(false);

  const muted = controlledMuted ?? innerMuted;

  // 仅当播放器进入视口（且标签页处于激活态）才加载并自动播放；离开视口立即暂停，避免后台自播抢跑或偷走流量
  useEffect(() => {
    const el = rootRef.current;
    if (!el) return;
    let intersecting = false;

    const syncVisibility = () => {
      const visible = intersecting && document.visibilityState === 'visible';
      inViewRef.current = visible;
      setInView(visible);
      if (visible) setActivated(true);
    };

    const io = new IntersectionObserver(
      (entries) => {
        intersecting = Boolean(entries[0]?.isIntersecting);
        syncVisibility();
      },
      { threshold: 0.25 },
    );
    io.observe(el);
    document.addEventListener('visibilitychange', syncVisibility);
    return () => {
      io.disconnect();
      document.removeEventListener('visibilitychange', syncVisibility);
    };
  }, []);

  useEffect(() => {
    if (!activated) return;
    if (!inView) {
      controller.current?.pause?.();
      return;
    }
    if (!userPausedRef.current) {
      controller.current?.play?.();
    }
  }, [activated, inView]);

  useEffect(() => {
    userPausedRef.current = false;
    setFailed(false);
    setAlive(false);
    setPlaying(inViewRef.current);
    setProgress({ time: 0, total: 0 });
  }, [vod.vod_id, retrySeed]);

  // 外部静音状态变化时同步到底层播放器
  useEffect(() => {
    if (controlledMuted === undefined) return;
    controller.current?.setMuted?.(controlledMuted);
  }, [controlledMuted]);

  // 进入视口开始播放后，12 秒仍未吐帧才判源站不可达，避免页面停在顶部时后台误触发重试态
  useEffect(() => {
    if (!activated || !inView || alive || failed) return;
    const timer = window.setTimeout(() => setFailed(true), 12000);
    return () => window.clearTimeout(timer);
  }, [vod.vod_id, retrySeed, activated, inView, alive, failed]);

  useEffect(
    () => () => {
      if (idleTimer.current) window.clearTimeout(idleTimer.current);
    },
    [],
  );

  function pokeControls() {
    setControlsShown(true);
    if (idleTimer.current) window.clearTimeout(idleTimer.current);
    idleTimer.current = window.setTimeout(() => setControlsShown(false), 2200);
  }

  function togglePlay() {
    if (!activated) {
      userPausedRef.current = false;
      setActivated(true);
      setPlaying(true);
      pokeControls();
      return;
    }
    const pausedNow = controller.current?.state?.().paused ?? !playing;
    if (pausedNow) {
      userPausedRef.current = false;
      controller.current?.play?.();
      setPlaying(true);
    } else {
      userPausedRef.current = true;
      controller.current?.pause?.();
      setPlaying(false);
    }
    pokeControls();
  }

  function toggleMuted() {
    const next = !muted;
    controller.current?.setMuted?.(next);
    if (onMutedChange) onMutedChange(next);
    else setInnerMuted(next);
    pokeControls();
  }

  const pct = progress.total > 0 ? Math.min(100, Math.max(0, (progress.time / progress.total) * 100)) : 0;
  const showBar = controlsShown || !playing || scrubbing;

  return (
    <div
      ref={rootRef}
      className={`trailer-mini is-${barVariant}${showBar ? ' is-bar-visible' : ''}`}
      onMouseEnter={pokeControls}
      onMouseMove={pokeControls}
      onMouseLeave={() => {
        if (idleTimer.current) window.clearTimeout(idleTimer.current);
        setControlsShown(false);
      }}
    >
      {failed ? (
        <div className="trailer-mini__fail">
          {poster ? <img src={poster} alt="" className="trailer-mini__fail-bg" /> : null}
          <div className="trailer-mini__fail-scrim" aria-hidden />
          <div className="trailer-mini__fail-body">
            <p className="trailer-mini__fail-title">预告片暂无法播放</p>
            <div className="trailer-mini__fail-actions">
              <button
                type="button"
                className="trailer-mini__retry"
                onClick={() => setRetrySeed((n) => n + 1)}
              >
                <ArrowClockwise size={15} weight="bold" aria-hidden />
                刷新重试
              </button>
              <Link
                to="/detail/$vodId"
                params={{ vodId: String(vod.vod_id) }}
                className="trailer-mini__detail"
              >
                查看正片
              </Link>
            </div>
          </div>
        </div>
      ) : (
        <>
          <div className="trailer-mini__surface" onClick={togglePlay}>
            {activated ? (
              <Suspense
                fallback={poster ? <img src={poster} alt="" className="size-full object-contain" /> : null}
              >
                <LazyPlayer
                  key={`${vod.vod_id}-${retrySeed}`}
                  src={streamURL(vod.vod_id)}
                  poster={poster}
                  title={vod.vod_name}
                  startAt={0}
                  limitSec={0}
                  danmaku={NO_DANMAKU}
                  autoplay={inView}
                  muted={muted}
                  hideControls
                  disablePauseAd
                  disableDanmu
                  onController={(c) => {
                    controller.current = c;
                    c.setMuted?.(muted);
                    setPlaying(!(c.state?.().paused ?? false));
                  }}
                  onTime={() => {
                    setAlive(true);
                    const st = controller.current?.state?.();
                    if (st) setProgress({ time: st.time, total: st.duration });
                  }}
                  onPlay={() => setPlaying(true)}
                  onPause={() => setPlaying(false)}
                  onEnded={() => {
                    if (!inViewRef.current) return;
                    if (onEnded) {
                      onEnded();
                    } else {
                      controller.current?.seek?.(0);
                      controller.current?.play?.();
                    }
                  }}
                  onLimit={() => undefined}
                  onExpired={() => setFailed(true)}
                />
              </Suspense>
            ) : poster ? (
              <img src={poster} alt="" className="size-full object-contain" />
            ) : null}
          </div>

          <div className="trailer-mini__bar" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              className="trailer-mini__btn"
              aria-label={playing ? '暂停' : '播放'}
              onClick={togglePlay}
            >
              {playing ? <Pause size={24} weight="fill" /> : <Play size={24} weight="fill" />}
            </button>

            <div className={`trailer-mini__progress${scrubbing ? ' is-scrubbing' : ''}`}>
              <div className="trailer-mini__track">
                <div className="trailer-mini__fill" style={{ width: `${pct}%` }} />
                <span className="trailer-mini__knob" style={{ left: `${pct}%` }} aria-hidden />
              </div>
              <input
                className="trailer-mini__range"
                type="range"
                min={0}
                max={progress.total || 0}
                step={0.1}
                value={Math.min(progress.time, progress.total || 0)}
                aria-label="播放进度"
                onPointerDown={() => setScrubbing(true)}
                onPointerUp={() => setScrubbing(false)}
                onBlur={() => setScrubbing(false)}
                onChange={(e) => {
                  const val = Number(e.target.value);
                  setProgress((p) => ({ ...p, time: val }));
                  controller.current?.seek?.(val);
                  pokeControls();
                }}
              />
            </div>

            <button
              type="button"
              className="trailer-mini__btn"
              aria-label={muted ? '取消静音' : '静音'}
              onClick={toggleMuted}
            >
              {muted ? <SpeakerSlash size={24} weight="fill" /> : <SpeakerHigh size={24} weight="fill" />}
            </button>
          </div>
        </>
      )}
    </div>
  );
}
