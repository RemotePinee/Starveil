import { lazy, Suspense, useEffect } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useSession } from '@/shared/api/auth';
import { useSite, useStartup } from '@/shared/api/config';
import { homeKeys } from '@/shared/api/queryKeys';
import type { Spotlight } from '@/shared/api/types';
import { fetchHistory, fetchTopics } from '@/shared/api/community';
import { buttonClass } from '@/shared/ui/Button';
import { EmptyState, ErrorState, PageLoading } from '@/shared/ui/States';
import { Reveal } from '@/shared/ui/Reveal';
import { Hero } from './Hero';
import { BlockRail } from './BlockRail';
import { ContinueRail, TopicRail } from './DiscoverRails';
import { QuickLinks } from './QuickLinks';
import { SpotlightRail } from './SpotlightRail';
import { moduleOrder, type HomeModule } from './modules';
import { useBanners, useBlocks, useFallbackVods, useLinks, useSpotlight } from './useHomeData';
import { fetchTrailerBoard } from './api';

// 预告板块与播放器内核独立拆包：首屏不下载 xgplayer 与 800 行预告样式。
const LazyTrailerRail = lazy(() =>
  import('./TrailerRail').then((m) => ({ default: m.TrailerRail })),
);

export function HomePage() {
  const site = useSite();
  const startup = useStartup();
  const modules = moduleOrder(startup.data?.home_modules);
  const moduleSet = new Set(modules);
  const startupKnown = Boolean(startup.data);
  const want = (mod: HomeModule) => !startupKnown || moduleSet.has(mod);

  const banners = useBanners(want('banner'));
  const blocks = useBlocks(want('blocks'));
  const links = useLinks(want('links'));
  const featured = useSpotlight('featured', want('featured'));
  const hot = useSpotlight('hot', want('hot'));
  const guess = useSpotlight('guess', want('guess'));

  const needFallback =
    (moduleSet.has('hot') && hot.isFetched && (hot.data?.vods.length ?? 0) === 0) ||
    (moduleSet.has('guess') && guess.isFetched && (guess.data?.vods.length ?? 0) === 0);
  const fallback = useFallbackVods(needFallback);
  const queryClient = useQueryClient();

  useEffect(() => {
    document.title = site.data?.name ? `${site.data.name} · 首页` : 'Starveil';
  }, [site.data?.name]);

  const trailerBoard = useQuery({
    queryKey: ['home', 'trailer-board'],
    queryFn: fetchTrailerBoard,
    enabled: moduleSet.has('trailer'),
    staleTime: 30 * 1000,
    retry: 1,
  });
  const session = useSession();
  const topics = useQuery({
    queryKey: ['topics'],
    queryFn: fetchTopics,
    enabled: moduleSet.has('topic'),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });
  const history = useQuery({
    queryKey: ['account', 'history'],
    queryFn: fetchHistory,
    enabled: Boolean(session.data) && moduleSet.has('continue'),
    staleTime: 30 * 1000,
    retry: 1,
  });

  const bannerList = banners.data?.list ?? [];
  const blockList = blocks.data?.list ?? [];
  const linkList = links.data?.list ?? [];
  const fallbackVods = fallback.data?.list ?? [];
  const topicList = topics.data?.list ?? [];
  const historyList = history.data?.list ?? [];
  const spotlights = { featured: featured.data, hot: hot.data, guess: guess.data };

  const spotlightFor = (slot: 'featured' | 'hot' | 'guess'): Spotlight | null => {
    const data = spotlights[slot];
    if (data && data.vods.length > 0) return data;
    if (slot === 'featured') return null;
    const slice = slot === 'hot' ? fallbackVods.slice(3) : fallbackVods.length > 6 ? fallbackVods.slice(6) : fallbackVods;
    if (slice.length === 0) return null;
    return {
      title: data?.title || (slot === 'hot' ? '热度榜' : '猜你喜欢'),
      subtitle: data?.subtitle || '',
      vods: slice,
    };
  };

  const loading =
    banners.isLoading ||
    blocks.isLoading ||
    links.isLoading ||
    featured.isLoading ||
    hot.isLoading ||
    guess.isLoading ||
    topics.isLoading ||
    history.isLoading;
  const failed =
    banners.isError && blocks.isError && links.isError && featured.isError && hot.isError && guess.isError;
  const hasContent =
    bannerList.length > 0 ||
    blockList.length > 0 ||
    linkList.length > 0 ||
    topicList.length > 0 ||
    historyList.length > 0 ||
    fallbackVods.length > 0 ||
    Object.values(spotlights).some((value) => (value?.vods.length ?? 0) > 0);

  const retry = () => {
    void queryClient.invalidateQueries({ queryKey: homeKeys.all });
    void queryClient.invalidateQueries({ queryKey: ['topics'] });
    void queryClient.invalidateQueries({ queryKey: ['account', 'history'] });
  };

  if (loading && !hasContent) return <PageLoading />;
  if (failed && !hasContent) return <ErrorState message="首页内容加载失败" onRetry={retry} />;

  const hasHero = modules[0] === 'banner' && bannerList.length > 0;

  const renderModule = (module: HomeModule) => {
    switch (module) {
      case 'banner':
        return <Hero key="banner" banners={bannerList} />;
      case 'links':
        return <QuickLinks key="links" links={linkList} />;
      case 'blocks':
        return blockList.map((block, idx) => (
          <BlockRail key={block.id} block={block} eager={!hasHero && idx === 0} />
        ));
      case 'continue':
        return <ContinueRail key="continue" items={historyList} />;
      case 'topic':
        return <TopicRail key="topic" topics={topicList} />;
      case 'trailer': {
        const picked = trailerBoard.data?.vods ?? [];
        return picked.length > 0 ? (
          <Suspense key="trailer" fallback={null}>
            <LazyTrailerRail items={picked} board={trailerBoard.data} />
          </Suspense>
        ) : null;
      }
      case 'featured':
      case 'hot':
      case 'guess': {
        const data = spotlightFor(module);
        return data ? <SpotlightRail key={module} slot={module} data={data} /> : null;
      }
      default:
        return null;
    }
  };

  const rendered = modules.flatMap((module, index) => {
    if (module === 'banner') {
      const hero = renderModule(module);
      return hero ? [hero] : [];
    }
    if (module === 'blocks') {
      return blockList.map((block, idx) => (
        <Reveal key={`block-${block.id}`} delay={60}>
          <BlockRail block={block} eager={!hasHero && idx === 0} />
        </Reveal>
      ));
    }
    const node = renderModule(module);
    return node ? [<Reveal key={`module-${module}-${index}`} delay={60}>{node}</Reveal>] : [];
  });

  return (
    <main className={modules[0] === 'banner' ? '' : 'screen-pad'}>
      {rendered}
      {!rendered.length ? (
        <div className="page-shell">
          <EmptyState
            title="内容正在准备中"
            hint="稍后刷新，或者先去榜单看看"
            action={
              <button
                type="button"
                onClick={retry}
                className={buttonClass('secondary', 'md')}
              >
                重新加载
              </button>
            }
          />
        </div>
      ) : null}
    </main>
  );
}
