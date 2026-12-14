import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import { ArrowClockwise, FilmSlate, Heart, ImageBroken, Play } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import { useSiteName } from '@/shared/api/config';
import { useFavoriteIds, useFavoriteToggle } from '@/shared/api/favorites';
import type { VodDetail } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { buildDetailHeroCandidates, resolveDetailHeroMedia } from './detailHeroModel';

type Props = {
  vod: VodDetail;
  meta: string[];
  showScore: boolean;
  playTarget: { sid: number; nid: number } | null;
  resumeTarget?: { sid: number; nid: number; label: string } | null;
  /** 由列表卡片携带的封面图：在详情高清横图解码完成前承接底图，消除黑闪。 */
  placeholderPoster?: string;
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
  resumeTarget,
  placeholderPoster,
  candidates,
}: Props & { candidates: ReturnType<typeof buildDetailHeroCandidates> }) {
  const siteName = useSiteName();
  const location = useLocation();
  const session = useSession();
  const { ids: favoriteIds } = useFavoriteIds();
  const favToggle = useFavoriteToggle();
  const favorited = Boolean(session.data) && favoriteIds.has(vod.vod_id);
  const effectivePlay = resumeTarget ?? playTarget;
  const [failedCount, setFailedCount] = useState(0);
  const [loadedUrl, setLoadedUrl] = useState('');
  const [instant, setInstant] = useState(false);
  const [retryNonce, setRetryNonce] = useState(0);
  const imgRef = useRef<HTMLImageElement>(null);
  const genRef = useRef(0);

  const media = resolveDetailHeroMedia(candidates, failedCount, loadedUrl);
  const currentUrl = media.current?.url ?? '';

  const markFailed = useCallback(
    (url: string) => {
      if (!url) return;
      genRef.current += 1;
      setLoadedUrl((prev) => (prev === url ? '' : prev));
      setInstant(false);
      setFailedCount((prev) => (candidates[prev]?.url === url ? prev + 1 : prev));
    },
    [candidates],
  );

  const markLoaded = useCallback(
    (url: string, el: HTMLImageElement, sync: boolean) => {
      if (!url) return;
      if (el.naturalWidth === 0) {
        markFailed(url);
        return;
      }
      if (sync) {
        setInstant(true);
        setLoadedUrl(url);
        return;
      }
      const gen = genRef.current;
      if (typeof el.decode === 'function') {
        void el
          .decode()
          .catch(() => undefined)
          .finally(() => {
            if (genRef.current === gen) {
              setInstant(false);
              setLoadedUrl(url);
            }
          });
        return;
      }
      setInstant(false);
      setLoadedUrl(url);
    },
    [markFailed],
  );

  // 首帧绘制前同步检查浏览器缓存命中：命中直接零闪烁立显，彻底消除 DetailSkeleton -> DetailHero 瞬闪。
  useLayoutEffect(() => {
    genRef.current += 1;
    const el = imgRef.current;
    if (!el || !currentUrl || !el.complete) return;
    markLoaded(currentUrl, el, true);
  }, [currentUrl, retryNonce, markLoaded]);

  const handleRetry = () => {
    setFailedCount(0);
    setLoadedUrl('');
    setInstant(false);
    setRetryNonce((n) => n + 1);
  };

  const showPlaceholderBg =
    Boolean(placeholderPoster) && !(instant && media.status === 'ready') && placeholderPoster !== currentUrl;

  return (
    <section className="detail-hero" data-hero-status={media.status} data-hero-kind={media.current?.kind ?? 'none'}>
      <div className={cn('detail-fallback', media.status === 'loading' && 'is-loading')} aria-hidden />
      {showPlaceholderBg ? (
        <img
          src={placeholderPoster}
          alt=""
          aria-hidden
          className={cn(
            'detail-bg is-portrait',
            media.status === 'ready' ? 'is-fading-out' : 'is-ready is-instant',
          )}
        />
      ) : null}
      {media.current ? (
        <img
          ref={imgRef}
          key={`${retryNonce}:${media.current.url}`}
          src={media.current.url}
          alt=""
          decoding="async"
          fetchPriority="high"
          onLoad={(e) => markLoaded(currentUrl, e.currentTarget, false)}
          onError={() => markFailed(currentUrl)}
          className={cn(
            'detail-bg',
            media.status === 'ready' && 'is-ready',
            instant && 'is-instant',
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
            {effectivePlay ? (
              <Link
                to="/watch/$vodId/$sid/$nid"
                params={{
                  vodId: String(vod.vod_id),
                  sid: String(effectivePlay.sid),
                  nid: String(effectivePlay.nid),
                }}
                className="detail-play"
              >
                <Play weight="fill" className="size-4" aria-hidden />
                {resumeTarget ? `继续观看 · ${resumeTarget.label}` : '播放'}
              </Link>
            ) : null}
            {session.data ? (
              <button
                type="button"
                disabled={favToggle.isPending}
                aria-pressed={favorited}
                onClick={() => favToggle.mutate({ vodId: vod.vod_id, nextFavorited: !favorited })}
                className="detail-ghost"
              >
                <Heart
                  weight={favorited ? 'fill' : 'bold'}
                  className={cn('size-4', favorited && 'text-danger')}
                  aria-hidden
                />
                {favorited ? '已收藏' : '收藏'}
              </button>
            ) : (
              <Link to="/login" search={{ redirect: location.pathname }} className="detail-ghost">
                <Heart weight="bold" className="size-4" aria-hidden />
                收藏
              </Link>
            )}
            <Link to="/filter" className="detail-ghost">
              更多影片
            </Link>
          </div>
        </div>

        <HeroVisualDock
          media={media}
          vodName={vod.vod_name}
          placeholderPoster={placeholderPoster}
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
  placeholderPoster,
  onRetry,
  onPosterError,
}: {
  media: ReturnType<typeof resolveDetailHeroMedia>;
  vodName: string;
  placeholderPoster?: string;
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

  if (media.status === 'loading' && placeholderPoster && media.isPortraitFallback) {
    return (
      <figure className="detail-poster-dock" aria-label={`${vodName} 竖版封面`}>
        <img src={placeholderPoster} alt="" decoding="async" className="detail-poster-img" />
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
