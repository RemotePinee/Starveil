import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { ArrowClockwise, FilmSlate, ImageBroken, Play } from '@phosphor-icons/react';
import { useSiteName } from '@/shared/api/config';
import type { VodDetail } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { buildDetailHeroCandidates, resolveDetailHeroMedia } from './detailHeroModel';

type Props = {
  vod: VodDetail;
  meta: string[];
  showScore: boolean;
  playTarget: { sid: number; nid: number } | null;
};

/**
 * 详情页头部主视觉区：按「横图 -> 幻灯片图 -> 竖图兜底」顺序加载，
 * 缺图或全部图加载失败时展示明确的状态占位与重试入口。
 */
export function DetailHero(props: Props) {
  const candidates = useMemo(
    () =>
      buildDetailHeroCandidates({
        vod_pic_slide: props.vod.vod_pic_slide,
        vod_pic_banner: props.vod.vod_pic_banner,
        vod_pic: props.vod.vod_pic,
      }),
    [props.vod.vod_pic_slide, props.vod.vod_pic_banner, props.vod.vod_pic],
  );
  const candidatesKey = candidates.map((item) => item.url).join('|');

  return <DetailHeroStage key={`${props.vod.vod_id}:${candidatesKey}`} {...props} candidates={candidates} />;
}

function DetailHeroStage({
  vod,
  meta,
  showScore,
  playTarget,
  candidates,
}: Props & { candidates: ReturnType<typeof buildDetailHeroCandidates> }) {
  const siteName = useSiteName();
  const [failedCount, setFailedCount] = useState(0);
  const [loadedUrl, setLoadedUrl] = useState('');
  const [retryNonce, setRetryNonce] = useState(0);
  const imgRef = useRef<HTMLImageElement>(null);

  const media = resolveDetailHeroMedia(candidates, failedCount, loadedUrl);
  const currentUrl = media.current?.url ?? '';

  const markFailed = useCallback(
    (url: string) => {
      if (!url) return;
      setLoadedUrl((prev) => (prev === url ? '' : prev));
      setFailedCount((prev) => (candidates[prev]?.url === url ? prev + 1 : prev));
    },
    [candidates],
  );

  const markLoaded = useCallback((url: string, naturalWidth: number) => {
    if (!url) return;
    if (naturalWidth === 0) {
      markFailed(url);
      return;
    }
    setLoadedUrl(url);
  }, [markFailed]);

  // 浏览器缓存秒出时避免首帧遗漏 onLoad
  useEffect(() => {
    const el = imgRef.current;
    if (!el || !currentUrl || !el.complete) return;
    markLoaded(currentUrl, el.naturalWidth);
  }, [currentUrl, retryNonce, markLoaded]);

  const handleRetry = () => {
    setFailedCount(0);
    setLoadedUrl('');
    setRetryNonce((n) => n + 1);
  };

  return (
    <section className="detail-hero" data-hero-status={media.status} data-hero-kind={media.current?.kind ?? 'none'}>
      <div className={cn('detail-fallback', media.status === 'loading' && 'is-loading')} aria-hidden />
      {media.current ? (
        <img
          ref={imgRef}
          key={`${retryNonce}:${media.current.url}`}
          src={media.current.url}
          alt=""
          decoding="async"
          fetchPriority="high"
          onLoad={(e) => markLoaded(currentUrl, e.currentTarget.naturalWidth)}
          onError={() => markFailed(currentUrl)}
          className={cn(
            'detail-bg',
            media.status === 'ready' && 'is-ready',
            media.isPortraitFallback && 'is-portrait',
          )}
        />
      ) : null}
      <div className="detail-shade" />

      <div className="page-shell detail-hero-grid">
        <div className="detail-copy">
          <p className="detail-kicker">影视详情 · {siteName}</p>
          <h1 className="detail-title">{vod.vod_name}</h1>
          <ul className="detail-tags">
            {meta.map((item) => (
              <li key={item}>{item}</li>
            ))}
            {showScore ? <li className="is-score">{vod.vod_score}</li> : null}
          </ul>
          <p className="detail-desc">{vod.vod_blurb || '暂无简介。'}</p>
          <div className="detail-actions">
            {playTarget ? (
              <Link
                to="/watch/$vodId/$sid/$nid"
                params={{
                  vodId: String(vod.vod_id),
                  sid: String(playTarget.sid),
                  nid: String(playTarget.nid),
                }}
                className="detail-play"
              >
                <Play weight="fill" className="size-4" aria-hidden />
                播放
              </Link>
            ) : null}
            <Link to="/filter" className="detail-ghost">
              更多影片
            </Link>
          </div>
        </div>

        <HeroVisualDock
          media={media}
          vodName={vod.vod_name}
          onRetry={handleRetry}
          onPosterError={() => markFailed(currentUrl)}
        />
      </div>
    </section>
  );
}

function HeroVisualDock({
  media,
  vodName,
  onRetry,
  onPosterError,
}: {
  media: ReturnType<typeof resolveDetailHeroMedia>;
  vodName: string;
  onRetry: () => void;
  onPosterError: () => void;
}) {
  if (media.status === 'ready' && media.isPortraitFallback && media.current) {
    return (
      <figure className="detail-poster-dock" aria-label={`${vodName} 竖版封面`}>
        <img src={media.current.url} alt="" decoding="async" onError={onPosterError} className="detail-poster-img" />
        <figcaption className="detail-poster-badge">竖图兜底</figcaption>
      </figure>
    );
  }

  if (media.status === 'loading' && media.current) {
    return (
      <div className="detail-loading-pill" role="status" aria-live="polite">
        <span className="detail-loading-dot" aria-hidden />
        <span>正在载入{media.current.label}…</span>
      </div>
    );
  }

  if (media.status === 'empty' || media.status === 'error') {
    const isError = media.status === 'error';
    return (
      <div className={cn('detail-status-card', isError && 'is-error')} role="status" aria-live="polite">
        <span className="detail-status-corner is-tl" aria-hidden />
        <span className="detail-status-corner is-tr" aria-hidden />
        <span className="detail-status-corner is-bl" aria-hidden />
        <span className="detail-status-corner is-br" aria-hidden />

        <div className="detail-status-icon" aria-hidden>
          {isError ? <ImageBroken weight="duotone" className="size-6" /> : <FilmSlate weight="duotone" className="size-6" />}
        </div>
        <div className="detail-status-body">
          <div className="detail-status-head">
            <span className="detail-status-pill">{isError ? '图片异常' : '暂无图片'}</span>
            <p className="detail-status-title">{isError ? '封面图片加载失败' : '暂无影片封面图'}</p>
          </div>
          <p className="detail-status-desc">
            {isError
              ? `已按「${media.attemptedText}」顺序尝试，均无法加载`
              : '未配置横图、幻灯片图与竖图，当前使用默认展台背景'}
          </p>
        </div>
        {isError ? (
          <button type="button" className="detail-status-retry" onClick={onRetry}>
            <ArrowClockwise className="size-3.5" aria-hidden />
            重新加载
          </button>
        ) : null}
      </div>
    );
  }

  return null;
}
