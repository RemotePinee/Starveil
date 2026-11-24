import { useEffect } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useSession } from '@/shared/api/auth';
import { useSite, useStartup } from '@/shared/api/config';
import { homeKeys } from '@/shared/api/queryKeys';
import type { Spotlight } from '@/shared/api/types';
import { fetchHistory, fetchTopics } from '@/shared/api/community';
import { EmptyState, ErrorState, PageLoading } from '@/shared/ui/States';
import { Reveal } from '@/shared/ui/Reveal';
import { Hero } from './Hero';
import { BlockRail } from './BlockRail';
import { ContinueRail, TopicRail } from './DiscoverRails';
import { QuickLinks } from './QuickLinks';
import { SpotlightRail } from './SpotlightRail';
import { moduleOrder, type HomeModule } from './modules';
import { useBanners, useBlocks, useFallbackVods, useLinks, useSpotlight } from './useHomeData';
import { TrailerRail } from './TrailerRail';
import { fetchTrailerBoard, fetchTrailers } from './api';

export function HomePage() {
  const site = useSite();
  const startup = useStartup();
  const banners = useBanners();
  const blocks = useBlocks();
  const links = useLinks();
  const featured = useSpotlight('featured');
  const hot = useSpotlight('hot');
  const guess = useSpotlight('guess');
  const fallback = useFallbackVods();
  const queryClient = useQueryClient();

  useEffect(() => {
    document.title = site.data?.name ? `${site.data.name} · 首页` : 'Starveil';
  }, [site.data?.name]);

  const modules = moduleOrder(startup.data?.home_modules);

  // 新片预告：只有后台配了过滤分类才请求。那些分类被服务端从片库列表、搜索和
  // 筛选分类树里排除了，首页这一行是它们唯一的出口；失败不计入整页 failed，
  // 它只是一个可选模块，不能因为预告拉不到就让整页进错误态。
  const filterTypeIds = startup.data?.filter_type_ids ?? [];
  const trailers = useQuery({
    queryKey: ['home', 'trailer', filterTypeIds],
    queryFn: () => fetchTrailers(filterTypeIds),
    enabled: filterTypeIds.length > 0 && modules.includes('trailer'),
  });
  // 板块展示配置（模式 + 透明主视觉索引）：与片子分两个请求，
  // 它挂了也只是退回"不抠图"版式，不影响整块能不能出。
  const trailerBoard = useQuery({
    queryKey: ['home', 'trailer-board'],
    queryFn: fetchTrailerBoard,
    enabled: modules.includes('trailer'),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });
  const session = useSession();
  const topics = useQuery({
    queryKey: ['topics'],
    queryFn: fetchTopics,
    enabled: modules.includes('topic'),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });
  // 继续观看依赖登录态；未登录不发请求，也不在首页占位。
  const history = useQuery({
    queryKey: ['account', 'history'],
    queryFn: fetchHistory,
    enabled: Boolean(session.data) && modules.includes('continue'),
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

  /**
   * 卡片位为空时按 App 的口径回退到主列表切片：
   * 主列表取 20 条，热度榜 drop(3) 得 17 条，猜你喜欢 drop(6) 得 14 条（不足则整段）。
   * Web 不再按固定张数二次截断；横向溢出由 ScrollRail 翻页。
   */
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

  const renderModule = (module: HomeModule) => {
    switch (module) {
      case 'banner':
        return <Hero key="banner" banners={bannerList} />;
      case 'links':
        return <QuickLinks key="links" links={linkList} />;
      case 'blocks':
        return blockList.map((block) => <BlockRail key={block.id} block={block} />);
      case 'continue':
        return <ContinueRail key="continue" items={historyList} />;
      case 'topic':
        return <TopicRail key="topic" topics={topicList} />;
      case 'trailer':
        return trailers.data?.list?.length ? (
          <TrailerRail key="trailer" items={trailers.data.list} board={trailerBoard.data} />
        ) : null;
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

  const hasHero = modules[0] === 'banner';
  const rendered = modules
    .map((module, index) => {
      const node = renderModule(module);
      if (!node) return null;
      if (module === 'banner') return node;
      return (
        <Reveal key={`module-${module}-${index}`} delay={index === 0 ? 0 : 40}>
          {node}
        </Reveal>
      );
    })
    .filter(Boolean);

  return (
    <div className={hasHero ? '' : 'screen-pad'}>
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
                className="rounded-control bg-raised px-5 py-2.5 text-kicker text-primary transition-colors hover:bg-overlay"
              >
                重新加载
              </button>
            }
          />
        </div>
      ) : null}
    </div>
  );
}
