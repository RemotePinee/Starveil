import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useLocation, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import {
  ArrowLeft,
  CaretDown,
  CaretUp,
  Check,
  DeviceMobile,
  Eye,
  Heart,
  ShareNetwork,
  Star,
} from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import { useSiteName, useStartup } from '@/shared/api/config';
import { useFavoriteIds, useFavoriteToggle } from '@/shared/api/favorites';
import { fetchVodPage } from '@/shared/api/vod';
import type { PlayURL } from '@/shared/api/types';
import { compactCount } from '@/shared/lib/format';
import { shortplayTypeIds } from '@/shared/lib/shortplay';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';
import { useTwoRowGrid } from '@/shared/lib/useTwoRowGrid';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { fetchShortPlayDetail } from './api';
import { ShortPlayAppDock } from './ShortPlayAppDock';
import { ShortPlayCard } from './ShortPlayCard';
import { ShortPlayDetailSkeleton, type ShortPlayNavSummary } from './ShortPlayDetailSkeleton';
import { ShortPlayEpisodeSection } from './ShortPlayEpisodeSection';
import './shortplay-detail.css';

async function copyText(text: string): Promise<boolean> {
  if (!text || typeof navigator === 'undefined' || !navigator.clipboard?.writeText) return false;
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

export function ShortPlayDetailPage() {
  const { vodId } = useParams({ from: '/shortplay/$vodId' });
  const id = Number(vodId);
  const location = useLocation();
  const navState = location.state as ShortPlayNavSummary | undefined;
  const siteName = useSiteName();
  const session = useSession();
  const startup = useStartup();
  const { ids: favoriteIds } = useFavoriteIds();
  const favToggle = useFavoriteToggle();

  const [selectedEp, setSelectedEp] = useState<{ nid: number; label: string } | null>(null);
  const [spotlightNonce, setSpotlightNonce] = useState(0);
  const [blurbOpen, setBlurbOpen] = useState(false);
  const [copiedTitle, setCopiedTitle] = useState(false);
  const [copiedLink, setCopiedLink] = useState(false);
  const [brokenRelatedIds, setBrokenRelatedIds] = useState<number[]>([]);
  const dockRef = useRef<HTMLElement>(null);

  const query = useQuery({
    queryKey: ['shortplay', 'detail', id],
    queryFn: () => fetchShortPlayDetail(id),
    enabled: Number.isInteger(id) && id > 0,
    staleTime: 3 * 60 * 1000,
    retry: 1,
  });

  const data = query.data;
  const configuredIds = shortplayTypeIds(startup.data);
  const serverRelated = (data?.vod_related ?? []).filter(
    (item) => item.vod_id !== id && Boolean(item.vod_pic) && (configuredIds.size === 0 || configuredIds.has(item.type_id)),
  );
  const relatedFallback = useQuery({
    queryKey: ['shortplay', 'related', data?.type_id],
    queryFn: () => fetchVodPage({ type: data?.type_id, page: 1, limit: 18 }),
    enabled: Boolean(data?.type_id) && serverRelated.length === 0,
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  const markRelatedBroken = useCallback((brokenId: number) => {
    setBrokenRelatedIds((prev) => (prev.includes(brokenId) ? prev : [...prev, brokenId]));
  }, []);

  useEffect(() => {
    setSelectedEp(null);
    setBlurbOpen(false);
    setCopiedTitle(false);
    setCopiedLink(false);
    setBrokenRelatedIds([]);
  }, [id]);

  useEffect(() => {
    document.title = data?.vod_name ? `${data.vod_name} · 短剧 · ${siteName}` : `短剧 · ${siteName}`;
  }, [data?.vod_name, siteName]);

  const posterSrc = data?.vod_pic || navState?.poster || '';
  const { imgRef, showImage, onError, onLoad } = useCoverImage(posterSrc);
  const rawRelated = serverRelated.length > 0 ? serverRelated : (relatedFallback.data?.list ?? []);
  const relatedPool = data
    ? rawRelated.filter(
        (item) => item.vod_id !== data.vod_id && Boolean(item.vod_pic) && !brokenRelatedIds.includes(item.vod_id),
      )
    : [];
  const twoRow = useTwoRowGrid(relatedPool.length);

  const triggerDockSpotlight = () => {
    setSpotlightNonce((n) => n + 1);
    if (typeof window !== 'undefined' && window.innerWidth < 1280) {
      dockRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
  };

  const handleSelectEpisode = (episode: PlayURL, number: number) => {
    const label = episode.name?.trim() || `第 ${number} 集`;
    setSelectedEp({ nid: episode.nid, label });
    triggerDockSpotlight();
  };

  const handleCopyTitle = async () => {
    if (!data?.vod_name) return;
    if (await copyText(data.vod_name)) {
      setCopiedTitle(true);
      window.setTimeout(() => setCopiedTitle(false), 2000);
    }
  };

  const handleShare = async () => {
    if (typeof window === 'undefined') return;
    if (await copyText(window.location.href)) {
      setCopiedLink(true);
      window.setTimeout(() => setCopiedLink(false), 2000);
    }
  };

  if (!Number.isInteger(id) || id <= 0 || query.isError) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="短剧加载失败" onRetry={() => void query.refetch()} />
        </div>
      </main>
    );
  }

  if (startup.isSuccess && configuredIds.size === 0) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <EmptyState title="还没配置短剧分类" hint="在后台「基础」里填写短剧分类 ID 后，这里才会出片" />
        </div>
      </main>
    );
  }

  if (data && configuredIds.size > 0 && !configuredIds.has(data.type_id)) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <EmptyState title="这部片不在短剧分类里" hint="回短剧列表看看，或去片库搜索" />
        </div>
      </main>
    );
  }

  if (query.isLoading || !data) {
    return <ShortPlayDetailSkeleton state={navState} />;
  }

  const sources = data.vod_play_list ?? [];
  const totalEpisodes = sources[0]?.urls.length ?? 0;
  const favorited = Boolean(session.data) && favoriteIds.has(data.vod_id);
  const score = data.vod_score && Number(data.vod_score) > 0 ? data.vod_score : '';
  const hitsLabel = compactCount(data.vod_hits);
  const metaChips = [
    data.vod_year,
    data.vod_area,
    data.type_name,
    data.vod_remarks,
    totalEpisodes > 0 && !data.vod_remarks.includes(String(totalEpisodes)) ? `共 ${totalEpisodes} 集` : '',
  ].filter(Boolean);
  const blurb = data.vod_blurb?.trim() || '暂无剧情简介。';
  const longBlurb = blurb.length > 130;
  const visibleRelated = relatedPool.slice(0, twoRow.limit);

  return (
    <main className="pb-20">
      <section className="sp-hero">
        <div className="sp-hero-backdrop" aria-hidden />
        {posterSrc ? <img src={posterSrc} alt="" aria-hidden className="sp-hero-bg" /> : null}
        <div className="sp-hero-scrim" aria-hidden />

        <div className="page-shell">
          <Link
            to="/shortplay"
            className="inline-flex items-center gap-1.5 rounded-pill bg-raised/70 px-3.5 py-1.5 text-micro text-secondary backdrop-blur transition-colors hover:bg-overlay hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            全部短剧
          </Link>

          <div className="sp-hero-grid">
            <div className="sp-poster-frame">
              {showImage ? (
                <img
                  ref={imgRef}
                  src={posterSrc}
                  alt={data.vod_name}
                  decoding="async"
                  fetchPriority="high"
                  onLoad={onLoad}
                  onError={onError}
                  className={`size-full object-cover ${IMG_FADE_CLASS}`}
                />
              ) : (
                <div className="grid size-full place-items-center bg-[linear-gradient(155deg,var(--color-overlay),var(--color-sunken))]">
                  <span className="font-display text-hero text-primary/12">{data.vod_name.slice(0, 1)}</span>
                </div>
              )}
              <span className="sp-poster-badge">
                <DeviceMobile className="size-3" weight="fill" aria-hidden />
                竖屏短剧
              </span>
              {score ? (
                <span className="sp-poster-score">
                  <Star className="size-3" weight="fill" aria-hidden />
                  {score}
                </span>
              ) : null}
              <div className="poster-scrim absolute inset-x-0 bottom-0 h-28" aria-hidden />
              {totalEpisodes > 0 || data.vod_remarks ? (
                <div className="sp-poster-foot">
                  <span className="truncate">{data.vod_remarks || `全 ${totalEpisodes} 集`}</span>
                  {totalEpisodes > 0 && data.vod_remarks && !data.vod_remarks.includes(String(totalEpisodes)) ? (
                    <span className="shrink-0 font-mono">{totalEpisodes} 集</span>
                  ) : null}
                </div>
              ) : null}
            </div>

            <div className="sp-info-col">
              <p className="eyebrow flex items-center gap-2 text-accent">
                <span>竖屏短剧</span>
                {data.type_name ? (
                  <>
                    <span className="opacity-40">·</span>
                    <span className="text-secondary">{data.type_name}</span>
                  </>
                ) : null}
              </p>

              <h1 className="sp-title">{data.vod_name}</h1>

              <div className="mt-4 flex flex-wrap items-center gap-2">
                {score ? (
                  <span className="sp-meta-chip is-gold">
                    <Star className="size-3" weight="fill" aria-hidden />
                    {score}
                  </span>
                ) : null}
                {metaChips.map((chip) => (
                  <span key={chip} className="sp-meta-chip">
                    {chip}
                  </span>
                ))}
                {hitsLabel ? (
                  <span className="sp-meta-chip">
                    <Eye className="size-3.5 text-tertiary" aria-hidden />
                    {hitsLabel} 热度
                  </span>
                ) : null}
              </div>

              <div className="mt-5">
                <p className={`text-body leading-7 text-secondary${longBlurb && !blurbOpen ? ' line-clamp-4' : ''}`}>
                  {blurb}
                </p>
                {longBlurb ? (
                  <button
                    type="button"
                    onClick={() => setBlurbOpen((open) => !open)}
                    className="mt-1.5 inline-flex items-center gap-1 text-micro text-tertiary transition-colors hover:text-primary"
                  >
                    {blurbOpen ? '收起简介' : '展开完整简介'}
                    {blurbOpen ? <CaretUp className="size-3" aria-hidden /> : <CaretDown className="size-3" aria-hidden />}
                  </button>
                ) : null}
              </div>

              <div className="mt-auto flex flex-wrap items-center gap-2.5 pt-6">
                <button
                  type="button"
                  onClick={triggerDockSpotlight}
                  className={buttonClass('primary', 'lg')}
                >
                  <DeviceMobile className="size-4" weight="fill" aria-hidden />
                  {selectedEp ? `前往 App 看 ${selectedEp.label}` : '扫码在 App 看全集'}
                </button>

                {session.data ? (
                  <button
                    type="button"
                    disabled={favToggle.isPending}
                    aria-pressed={favorited}
                    onClick={() => favToggle.mutate({ vodId: data.vod_id, nextFavorited: !favorited })}
                    className={buttonClass('secondary', 'lg')}
                  >
                    <Heart
                      weight={favorited ? 'fill' : 'bold'}
                      className={favorited ? 'size-4 text-danger' : 'size-4'}
                      aria-hidden
                    />
                    {favorited ? '已收藏' : '收藏同步到 App'}
                  </button>
                ) : (
                  <Link
                    to="/login"
                    search={{ redirect: location.pathname }}
                    className={buttonClass('secondary', 'lg')}
                  >
                    <Heart weight="bold" className="size-4" aria-hidden />
                    收藏同步到 App
                  </Link>
                )}

                <button
                  type="button"
                  onClick={() => void handleShare()}
                  className={buttonClass('ghost', 'lg')}
                >
                  {copiedLink ? <Check className="size-4 text-accent" aria-hidden /> : <ShareNetwork className="size-4" aria-hidden />}
                  {copiedLink ? '已复制链接' : '分享'}
                </button>
              </div>
            </div>

            <ShortPlayAppDock
              dockRef={dockRef}
              vodName={data.vod_name}
              selectedEpisodeLabel={selectedEp?.label}
              spotlightNonce={spotlightNonce}
              copiedTitle={copiedTitle}
              onCopyTitle={() => void handleCopyTitle()}
            />
          </div>
        </div>
      </section>

      {sources.length > 0 && totalEpisodes > 0 ? (
        <ShortPlayEpisodeSection
          sources={sources}
          selectedNid={selectedEp?.nid ?? null}
          onSelectEpisode={handleSelectEpisode}
        />
      ) : (
        <section className="page-shell mt-4">
          <EmptyState title="暂无剧集目录" hint="运营正在补充片源，稍后再来看看" compact />
        </section>
      )}

      {visibleRelated.length > 0 ? (
        <section className="page-shell mt-12" aria-label="更多同类型短剧">
          <div className="mb-5 flex items-baseline justify-between gap-4">
            <h2 className="text-title font-semibold text-primary">更多精彩短剧</h2>
            <Link to="/shortplay" className="text-kicker text-tertiary transition-colors hover:text-primary">
              全部短剧 ↗
            </Link>
          </div>
          <div className={twoRow.className} style={twoRow.style}>
            {visibleRelated.map((item) => (
              <ShortPlayCard
                key={item.vod_id}
                vod={item}
                hideOnError
                onImageError={markRelatedBroken}
                className="w-full"
              />
            ))}
          </div>
        </section>
      ) : null}
    </main>
  );
}
