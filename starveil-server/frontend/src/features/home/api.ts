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
 * 取 20 条，给「热度榜两行」和「猜你喜欢多切一点」留足素材；只多打一次列表接口。
 */
export const fetchHomeFallback = () => fetchVodPage({ page: 1, limit: 20 });

/**
 * 新片预告：按后台配置的过滤分类取一页。
 *
 * 这些分类在片库列表、搜索和筛选分类树里都是隐藏的（服务端 handler 层排除），
 * 只有显式传 type_ids 才拿得到——所以不能走 fetchHomeFallback 那条通用兜底。
 * 传多个分类是刻意支持的：后台的「过滤分类」是逗号分隔的一串，预告模块展示
 * 它们合并后的片子，不为每种用途各开一个模块。
 * 空数组表示运营没配，调用方不该发这个请求。
 */
export const fetchTrailers = (typeIds: number[], limit = 8) =>
  fetchVodPage({ page: 1, limit, type_ids: typeIds.join(',') });

/**
 * 预告板块的展示配置。
 *
 * mode = matting 时前端走"透明人物 + 羽化"版式，图片从 cutouts 里按 vod_id 取；
 * plain 时没有透明素材，用整幅剧照 + 渐变压暗，避免硬边照片直接贴在卡片里。
 */
export type TrailerBoard = {
  title: string;
  subtitle: string;
  mode: 'plain' | 'matting';
  cutouts: Record<string, string>;
};

/**
 * 预告板块的展示配置：模式（抠图/不抠图）与每部片的透明主视觉索引。
 *
 * 与 fetchTrailers 分两个请求是刻意的：片子来自 v1.vod（分类过滤），
 * 这里只出"怎么画"，任何一个挂了都不影响另一个。
 */
export const fetchTrailerBoard = () => api.get<TrailerBoard>('v1.main/trailer');
