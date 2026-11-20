import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useSite, useStartup } from '@/shared/api/config';
import { homeKeys } from '@/shared/api/queryKeys';
import type { Spotlight } from '@/shared/api/types';
import { EmptyState, ErrorState, PageLoading } from '@/shared/ui/States';
import { Hero } from './Hero';
import { BlockRail } from './BlockRail';
import { QuickLinks } from './QuickLinks';
import { SpotlightRail } from './SpotlightRail';
import { moduleOrder, type HomeModule } from './modules';
import { useBanners, useBlocks, useFallbackVods, useLinks, useSpotlight } from './useHomeData';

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
  const banner = banners.data?.list[0];
  const blockList = blocks.data?.list ?? [];
  const linkList = links.data?.list ?? [];
  const fallbackVods = fallback.data?.list ?? [];
  const spotlights = { featured: featured.data, hot: hot.data, guess: guess.data };

  /**
   * 卡片位为空时按 App 的口径回退到主列表切片：
   * 热度榜 drop(3)，猜你喜欢 drop(6)（不足则整段）。
   * 这不是 Web 自创，Android 的 HomeScreen 对空卡片位是同一套回退。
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
    banners.isLoading || blocks.isLoading || links.isLoading || featured.isLoading || hot.isLoading || guess.isLoading;
  const failed =
    banners.isError && blocks.isError && links.isError && featured.isError && hot.isError && guess.isError;
  const hasContent =
    Boolean(banner) ||
    blockList.length > 0 ||
    linkList.length > 0 ||
    fallbackVods.length > 0 ||
    Object.values(spotlights).some((value) => (value?.vods.length ?? 0) > 0);

  const retry = () => {
    void queryClient.invalidateQueries({ queryKey: homeKeys.all });
  };

  if (loading && !hasContent) return <PageLoading />;
  if (failed && !hasContent) return <ErrorState message="首页内容加载失败" onRetry={retry} />;

  const renderModule = (module: HomeModule) => {
    switch (module) {
      case 'banner':
        return banner ? <Hero key="banner" banner={banner} /> : null;
      case 'links':
        return <QuickLinks key="links" links={linkList} />;
      case 'blocks':
        return blockList.map((block) => <BlockRail key={block.id} block={block} />);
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

  return (
    <main className={banner ? 'pb-20' : 'pb-20 pt-32'}>
      <div className="flex flex-col gap-rail">
        {modules.map(renderModule)}
        {!hasContent ? (
          <div className="mx-auto w-full max-w-7xl px-page">
            <EmptyState title="内容正在准备中" hint="稍后刷新，或者先去榜单看看" />
          </div>
        ) : null}
      </div>
    </main>
  );
}
