/** Query key 只在这里定义，页面禁止手写数组。 */
export const homeKeys = {
  all: ['home'] as const,
  banners: () => [...homeKeys.all, 'banners'] as const,
  links: () => [...homeKeys.all, 'links'] as const,
  blocks: () => [...homeKeys.all, 'blocks'] as const,
  spotlight: (slot: 'featured' | 'hot' | 'guess') => [...homeKeys.all, 'spotlight', slot] as const,
  fallback: () => [...homeKeys.all, 'fallback'] as const,
};

export const vodKeys = {
  all: ['vod'] as const,
  list: (params: Record<string, unknown>) => [...vodKeys.all, 'list', params] as const,
  types: () => [...vodKeys.all, 'types'] as const,
  rank: (tab = 'list') => [...vodKeys.all, 'rank', tab] as const,
};
