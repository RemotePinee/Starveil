import { api } from '@/shared/api/client';
import { fetchVodPage } from '@/shared/api/vod';
import type { Banner, HomeBlock, HomeLink, Spotlight } from '@/shared/api/types';

export const fetchBanners = () => api.get<{ list: Banner[] }>('v1.main/banner');
export const fetchBlocks = () => api.get<{ list: HomeBlock[] }>('v1.main/category');
export const fetchLinks = () => api.get<{ list: HomeLink[] }>('v1.main/links');

export type SpotlightSlot = 'featured' | 'hot' | 'guess';
export const fetchSpotlight = (slot: SpotlightSlot) => api.get<Spotlight>(`v1.main/${slot}`);

/**
 * 首页兜底列表：运营没配卡片位时，按 App 的口径从主列表切片。
 * 12 条足够覆盖「热度榜 drop(3)」与「猜你喜欢 drop(6)」，不多打一次列表接口。
 */
export const fetchHomeFallback = () => fetchVodPage({ page: 1, limit: 12 });

