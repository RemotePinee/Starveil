import { useQuery } from '@tanstack/react-query';
import { homeKeys } from '@/shared/api/queryKeys';
import { fetchBanners, fetchBlocks, fetchHomeFallback, fetchLinks, fetchSpotlight } from './api';

const shared = {
  staleTime: 5 * 60 * 1000,
  retry: 1,
  refetchOnWindowFocus: false,
} as const;

export function useBanners() {
  return useQuery({ queryKey: homeKeys.banners(), queryFn: fetchBanners, ...shared });
}

export function useBlocks() {
  return useQuery({ queryKey: homeKeys.blocks(), queryFn: fetchBlocks, ...shared });
}

export function useLinks() {
  return useQuery({ queryKey: homeKeys.links(), queryFn: fetchLinks, ...shared });
}

export function useSpotlight(slot: 'featured' | 'hot' | 'guess') {
  return useQuery({ queryKey: homeKeys.spotlight(slot), queryFn: () => fetchSpotlight(slot), ...shared });
}

/** 卡片位没配时的兜底列表（App 也走这条切片，不是 Web 自创）。 */
export function useFallbackVods() {
  return useQuery({ queryKey: homeKeys.fallback(), queryFn: fetchHomeFallback, ...shared });
}
