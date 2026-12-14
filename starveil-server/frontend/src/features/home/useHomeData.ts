import { useQuery } from '@tanstack/react-query';
import { homeKeys } from '@/shared/api/queryKeys';
import { fetchBanners, fetchBlocks, fetchHomeFallback, fetchLinks, fetchSpotlight } from './api';

const shared = {
  staleTime: 5 * 60 * 1000,
  retry: 1,
  refetchOnWindowFocus: false,
} as const;

export function useBanners(enabled = true) {
  return useQuery({ queryKey: homeKeys.banners(), queryFn: fetchBanners, enabled, ...shared });
}

export function useBlocks(enabled = true) {
  return useQuery({ queryKey: homeKeys.blocks(), queryFn: fetchBlocks, enabled, ...shared });
}

export function useLinks(enabled = true) {
  return useQuery({ queryKey: homeKeys.links(), queryFn: fetchLinks, enabled, ...shared });
}

export function useSpotlight(slot: 'featured' | 'hot' | 'guess', enabled = true) {
  return useQuery({
    queryKey: homeKeys.spotlight(slot),
    queryFn: () => fetchSpotlight(slot),
    enabled,
    ...shared,
  });
}

/** 卡片位没配时的兜底列表：仅当 hot 或 guess 明确为空时按需拉取，避免首页白白多发一次 20 条查询。 */
export function useFallbackVods(enabled = true) {
  return useQuery({ queryKey: homeKeys.fallback(), queryFn: fetchHomeFallback, enabled, ...shared });
}
