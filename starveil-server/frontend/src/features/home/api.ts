import { api } from '@/shared/api/client';
import { fetchVodPage } from '@/shared/api/vod';
import type { Banner, HomeBlock, HomeLink, Spotlight, VodItem } from '@/shared/api/types';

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
/*
 * limit 取满（60 = 接口上限）：这一行展示的是**运营勾选的那几部**，
 * 只取前 8 条会出现「选了 4 部只显示 1 部」——被选的片不在前 8 里就丢了。
 * 预告分类总量本来就只有几十条，一次取全没有额外代价。
 */
export const fetchTrailers = (typeIds: number[], limit = 60) =>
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
  /**
   * 运营勾选上首页的 vod_id，顺序即展示顺序。
   *
   * 分类是素材池、这份清单才是编排结果：空数组表示还没挑过，
   * 首页整块不渲染（不回退成"展示整个分类"）。
   */
  picks?: number[];
  /**
   * 上首页清单里的影片本身（顺序即展示顺序）。
   *
   * 后端按清单取片下发，前端不再用"分类列表 ∩ picks"过滤：
   * 运营可以用「选片上传」把分类外的片拉进清单，只按分类窗口过滤它们会整体消失
   * （表现就是"勾了 4 部只显示 1 部"）。
   */
  vods?: VodItem[];
};

/**
 * 预告板块的展示配置：模式（抠图/不抠图）与每部片的透明主视觉索引。
 *
 * 与 fetchTrailers 分两个请求是刻意的：片子来自 v1.vod（分类过滤），
 * 这里只出"怎么画"，任何一个挂了都不影响另一个。
 */
export const fetchTrailerBoard = () => api.get<TrailerBoard>('v1.main/trailer');

/**
 * 预告片播放地址：后端按「第一播放源 + 第一集」给出唯一一条。
 *
 * 源站预告是多分P（预告1/预告2/…），首页只需要一支；
 * 让前端挑线路/集号会把"多地址"这件源站的事漏到界面层。
 */
export const fetchTrailerUrl = (vodId: number) =>
  api.get<{ url: string }>('v1.vod/trailerUrl', { vod_id: vodId }).then((r) => r.url);
