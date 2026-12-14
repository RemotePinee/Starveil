import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ArrowUpRight, Broadcast, Play, WarningCircle, X } from '@phosphor-icons/react';
import { useSiteName } from '@/shared/api/config';
import { fetchLive } from '@/shared/api/community';
import type { LiveChannel } from '@/shared/api/types';
import { safeExternalHref } from '@/shared/lib/format';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import type { PlayerDanmaku } from '@/shared/player/types';
import { PageHeader } from '@/shared/ui/PageHeader';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';

const LazyPlayer = lazy(() =>
  import('@/shared/player/Player').then((m) => ({ default: m.Player })),
);

const NO_DANMAKU: PlayerDanmaku[] = [];

export function LivePage() {
  const siteName = useSiteName();
  const [group, setGroup] = useState('');
  const [active, setActive] = useState<LiveChannel | null>(null);
  const [streamError, setStreamError] = useState(false);
  const stageRef = useRef<HTMLElement>(null);

  useEffect(() => {
    document.title = active ? `${active.name} · 直播 · ${siteName}` : `直播 · ${siteName}`;
  }, [active, siteName]);

  const query = useQuery({
    queryKey: ['live', group],
    queryFn: () => fetchLive(group),
    staleTime: 60 * 1000,
    retry: 1,
  });
  const groups = query.data?.groups ?? [];
  const showSkeleton = useDelayedLoading(query.isLoading);

  const selectChannel = (channel: LiveChannel) => {
    setActive(channel);
    setStreamError(false);
    window.requestAnimationFrame(() => {
      stageRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    });
  };

  const activeHref = active ? safeExternalHref(active.url) : '';

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <PageHeader
          title="直播"
          lead="按频道分类浏览，点击频道即可在站内直接播放 HLS 直播流。"
          actions={
            <span className="inline-flex items-center gap-2 text-kicker text-secondary">
              <span className="relative flex size-2">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-danger opacity-60" />
                <span className="relative inline-flex size-2 rounded-full bg-danger" />
              </span>
              正在直播
            </span>
          }
        />

        {active && activeHref ? (
          <section
            ref={stageRef}
            aria-label={`正在播放 ${active.name}`}
            className="mt-8 overflow-hidden rounded-panel bg-surface shadow-[var(--sf-shadow-card)]"
          >
            <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5">
              <div className="flex min-w-0 items-center gap-2.5">
                <span className="inline-flex items-center gap-1.5 rounded-pill bg-danger px-2.5 py-1 text-micro font-semibold text-onimage">
                  <span className="size-1.5 rounded-pill bg-onimage" aria-hidden />
                  LIVE
                </span>
                <h2 className="truncate text-title font-semibold text-primary">{active.name}</h2>
                {active.group ? <span className="text-micro text-tertiary">{active.group}</span> : null}
              </div>
              <div className="flex items-center gap-2">
                <a
                  href={activeHref}
                  target="_blank"
                  rel="noopener noreferrer"
                  className={buttonClass('secondary', 'sm')}
                >
                  新窗口打开
                  <ArrowUpRight className="size-3.5" aria-hidden />
                </a>
                <button
                  type="button"
                  aria-label="关闭直播播放器"
                  onClick={() => setActive(null)}
                  className="grid size-9 place-items-center rounded-pill bg-raised text-secondary transition-colors hover:bg-overlay hover:text-primary"
                >
                  <X className="size-4" aria-hidden />
                </button>
              </div>
            </div>

            <div className="relative aspect-video w-full bg-cinema">
              {streamError ? (
                <div className="grid size-full place-items-center px-6 text-center">
                  <div>
                    <WarningCircle className="mx-auto size-8 text-tertiary" aria-hidden />
                    <p className="mt-3 text-body text-onimage">该频道流暂无法在浏览器内解码（可能受源站跨域限制）</p>
                    <div className="mt-4 flex flex-wrap justify-center gap-2.5">
                      <button
                        type="button"
                        onClick={() => setStreamError(false)}
                        className={buttonClass('secondary', 'sm')}
                      >
                        重试播放
                      </button>
                      <a
                        href={activeHref}
                        target="_blank"
                        rel="noopener noreferrer"
                        className={buttonClass('primary', 'sm')}
                      >
                        外部播放器打开
                        <ArrowUpRight className="size-3.5" aria-hidden />
                      </a>
                    </div>
                  </div>
                </div>
              ) : (
                <Suspense
                  fallback={
                    <div className="grid size-full place-items-center">
                      <span className="size-10 animate-spin rounded-full border-2 border-onimage/20 border-t-onimage" />
                    </div>
                  }
                >
                  <LazyPlayer
                    key={active.id}
                    src={activeHref}
                    poster={active.img}
                    title={active.name}
                    startAt={0}
                    limitSec={0}
                    danmaku={NO_DANMAKU}
                    autoplay
                    isLive
                    disableDanmu
                    disablePauseAd
                    onTime={() => undefined}
                    onPause={() => undefined}
                    onLimit={() => undefined}
                    onExpired={() => setStreamError(true)}
                  />
                </Suspense>
              )}
            </div>
          </section>
        ) : null}

        <div className="sf-listing">
          {groups.length > 0 ? (
            <div className="sf-listing-toolbar flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => setGroup('')}
                className={`sf-filter-chip${group === '' ? ' is-active' : ''}`}
              >
                全部
              </button>
              {groups.map((item) => (
                <button
                  key={item.group || 'all'}
                  type="button"
                  onClick={() => setGroup(item.group)}
                  className={`sf-filter-chip${group === item.group ? ' is-active' : ''}`}
                >
                  {item.group || '未分组'}
                  <span className="ml-2 text-micro opacity-60">{item.count}</span>
                </button>
              ))}
            </div>
          ) : null}

          {query.isError ? (
            <div>
              <ErrorState message="直播加载失败" onRetry={() => void query.refetch()} />
            </div>
          ) : null}
          {showSkeleton ? (
            <div>
              <PosterGridSkeleton count={12} />
            </div>
          ) : null}
          {query.data && query.data.list.length === 0 ? (
            <div>
              <EmptyState title="当前分组没有频道" hint="换一个分组看看" compact />
            </div>
          ) : null}

          {query.data && query.data.list.length > 0 ? (
            <div className="grid grid-cols-2 gap-x-gutter gap-y-8 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
              {query.data.list.map((channel) => {
                const href = safeExternalHref(channel.url);
                const isSelected = active?.id === channel.id;
                return (
                  <button
                    key={channel.id}
                    type="button"
                    disabled={!href}
                    onClick={() => href && selectChannel(channel)}
                    className="group block min-w-0 text-left disabled:opacity-50"
                  >
                    <div
                      className={`relative aspect-video overflow-hidden rounded-poster bg-raised transition-shadow ${
                        isSelected ? 'ring-2 ring-accent' : ''
                      }`}
                    >
                      {channel.img ? (
                        <img
                          src={channel.img}
                          alt=""
                          loading="lazy"
                          decoding="async"
                          className="size-full object-cover transition-transform duration-700 group-hover:scale-[1.04]"
                        />
                      ) : (
                        <div className="absolute inset-0 grid place-items-center bg-[radial-gradient(circle_at_70%_20%,var(--color-accent-soft),transparent_58%),linear-gradient(140deg,var(--color-overlay),var(--color-sunken))]">
                          <Broadcast className="size-8 text-tertiary" aria-hidden />
                        </div>
                      )}
                      <div className="absolute inset-0 bg-canvas/0 transition-colors group-hover:bg-canvas/22" />
                      <span className="absolute left-3 top-3 inline-flex items-center gap-1.5 rounded-pill bg-danger px-2.5 py-1 text-micro font-semibold text-onimage">
                        <span className="size-1.5 rounded-pill bg-onimage" aria-hidden />
                        {isSelected ? '播放中' : '直播中'}
                      </span>
                      <span className="absolute right-3 top-3 grid size-7 place-items-center rounded-pill bg-scrim text-onimage opacity-0 transition-opacity group-hover:opacity-100">
                        <Play className="size-3.5" weight="fill" aria-hidden />
                      </span>
                    </div>
                    <p className="mt-3 line-clamp-1 text-body font-medium text-primary transition-colors group-hover:text-accent">
                      {channel.name}
                    </p>
                    <p className="mt-1 line-clamp-1 text-micro text-tertiary">{channel.group || '未分组'}</p>
                  </button>
                );
              })}
            </div>
          ) : null}
        </div>
      </div>
    </main>
  );
}
