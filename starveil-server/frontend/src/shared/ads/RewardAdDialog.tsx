import { useEffect, useRef, useState } from 'react';
import { ArrowUpRight, CheckCircle, SpinnerGap, X } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { ApiError } from '@/shared/api/client';
import { completeAd, reportAdProgress, startAdSession, type AdSession } from '@/shared/api/ads';
import { adHref, activeAd, adSeconds } from './ad';

type Phase = 'loading' | 'ready' | 'watching' | 'finishing' | 'done' | 'error';

type Props = {
  open: boolean;
  vodId: number;
  nid: number;
  onClose: () => void;
  onUnlocked: () => void;
};

/**
 * 激励视频：占满播放器画面，不打开居中弹窗。
 *
 * 服务端三步是契约：先领会话，观看期间每 5 秒报进度，倒计时结束才核销。
 * 页面不做本地解锁标记，`unlocked === 1` 后由调用方重取 playUrl 与 trySee。
 */
export function RewardAdDialog({ open, vodId, nid, onClose, onUnlocked }: Props) {
  const startup = useStartup();
  const ad = activeAd(startup.data?.ads?.sdk_excitation);
  const videoUrl = (startup.data?.ads?.ad_reward_video || '').trim();
  const [session, setSession] = useState<AdSession | null>(null);
  const [phase, setPhase] = useState<Phase>('loading');
  const [remaining, setRemaining] = useState(0);
  const [error, setError] = useState('');
  const position = useRef(0);
  const videoRef = useRef<HTMLVideoElement>(null);

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setPhase('loading');
    setSession(null);
    setError('');
    setRemaining(0);
    startAdSession(vodId, nid)
      .then((data) => {
        if (cancelled) return;
        setSession(data);
        setRemaining(Math.max(1, data.seconds || (ad ? adSeconds(ad) : 5)));
        setPhase('ready');
      })
      .catch((err) => {
        if (cancelled) return;
        setError(err instanceof ApiError ? err.message : '广告会话创建失败');
        setPhase('error');
      });
    return () => {
      cancelled = true;
    };
    // ad 只用于缺省秒数，不参与会话请求。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, vodId, nid]);

  useEffect(() => {
    position.current = Math.max(0, (session?.seconds ?? 0) - remaining);
  }, [session, remaining]);

  useEffect(() => {
    if (phase !== 'watching' || remaining <= 0) return;
    const timer = window.setTimeout(() => setRemaining((value) => Math.max(0, value - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [phase, remaining]);

  useEffect(() => {
    if (phase !== 'watching' || !session) return;
    void reportAdProgress(session.token, position.current).catch(() => undefined);
    const timer = window.setInterval(() => {
      void reportAdProgress(session.token, position.current).catch(() => undefined);
    }, 5000);
    return () => window.clearInterval(timer);
  }, [phase, session]);

  useEffect(() => {
    if (phase === 'watching' && session && remaining <= 0) setPhase('finishing');
  }, [phase, session, remaining]);

  useEffect(() => {
    if (phase !== 'finishing' || !session) return;
    let active = true;
    void (async () => {
      // 最后一笔进度：5 秒节流可能停在门槛前，complete 会按服务端保存的进度复核。
      await reportAdProgress(session.token, session.seconds).catch(() => undefined);
      if (!active) return;
      const data = await completeAd(session.token);
      if (!active) return;
      if (data.unlocked !== 1) {
        setError('广告已看完，但服务端未写入解锁记录');
        setPhase('error');
        return;
      }
      setPhase('done');
      onUnlocked();
    })().catch((err) => {
      if (!active) return;
      setError(err instanceof ApiError ? err.message : '广告核销失败');
      setPhase('error');
    });
    return () => {
      active = false;
    };
  }, [phase, session, onUnlocked]);

  if (!open) return null;

  const begin = () => {
    setPhase('watching');
    void videoRef.current?.play().catch(() => undefined);
  };

  const href = ad ? adHref(ad) : '';
  const title = ad?.title || '看广告解锁本集';
  const total = Math.max(1, session?.seconds || (ad ? adSeconds(ad) : 5));
  const progress = Math.min(100, Math.round(((total - remaining) / total) * 100));

  return (
    <div className="sf-ad-reward" role="region" aria-label="激励视频广告">
      <div className="sf-ad-reward-card">
        {videoUrl ? (
          <video
            ref={videoRef}
            src={videoUrl}
            poster={ad?.image || undefined}
            controls
            playsInline
            preload="metadata"
            className="sf-ad-reward-media"
          />
        ) : ad?.image ? (
          <img className="sf-ad-reward-media" src={ad.image} alt={title} />
        ) : (
          <div className="sf-ad-fallback" aria-hidden>
            STARVEIL
          </div>
        )}
        <span className="sf-ad-reward-shade" aria-hidden />

        <header className="sf-ad-reward-head">
          <span className="sf-ad-badge">广告 · 激励视频</span>
          <button type="button" className="sf-ad-reward-close" onClick={onClose} aria-label="关闭广告">
            <X className="size-4" aria-hidden />
          </button>
        </header>

        {phase === 'ready' ? (
          <button type="button" className="sf-ad-reward-start" onClick={begin}>
            <span>开始观看</span>
            <span className="sf-ad-reward-start-hint">观看 {total} 秒后解锁本集</span>
          </button>
        ) : null}

        <div className="sf-ad-reward-copy">
          <p className="sf-ad-reward-title">{title}</p>
          {ad?.subtitle ? <p className="sf-ad-reward-sub">{ad.subtitle}</p> : null}

          <div className="sf-ad-reward-foot">
            {phase === 'loading' ? (
              <span className="sf-ad-reward-state">
                <SpinnerGap className="size-4 animate-spin" aria-hidden />
                正在准备广告…
              </span>
            ) : null}
            {phase === 'ready' ? <span className="sf-ad-reward-state">点击画面开始观看</span> : null}
            {phase === 'watching' ? (
              <span className="sf-ad-reward-state">剩余 {remaining} 秒，可解锁本集</span>
            ) : null}
            {phase === 'finishing' ? (
              <span className="sf-ad-reward-state">
                <SpinnerGap className="size-4 animate-spin" aria-hidden />
                正在核销…
              </span>
            ) : null}
            {phase === 'done' ? (
              <span className="sf-ad-reward-state is-done">
                <CheckCircle className="size-4" aria-hidden />
                已解锁，正在恢复播放
              </span>
            ) : null}
            {phase === 'error' ? <span className="sf-ad-reward-state is-error">{error}</span> : null}

            {href ? (
              <a href={href} className="sf-ad-cta" target="_blank" rel="noopener noreferrer">
                了解详情
                <ArrowUpRight className="size-3.5" aria-hidden />
              </a>
            ) : null}
            {phase === 'done' || phase === 'error' ? (
              <button type="button" className="sf-ad-reward-finish" onClick={onClose}>
                {phase === 'done' ? '继续观看' : '关闭'}
              </button>
            ) : null}
          </div>

          {phase === 'watching' ? (
            <span className="sf-ad-reward-progress" aria-hidden>
              <span style={{ width: `${progress}%` }} />
            </span>
          ) : null}
        </div>
      </div>
    </div>
  );
}
