import { api } from '@/shared/api/client';
import type { RankCatalog } from '@/shared/api/types';
import type { RankTab } from './searchParams';

const ORDER_BY: Record<RankTab, string | undefined> = {
  list: undefined,
  week: 'vod_hits_week desc',
  day: 'vod_hits_day desc',
};

export const fetchRankCatalog = (tab: RankTab = 'list') =>
  api.get<RankCatalog>('v1.vod/vodPhbAll', {
    limit: 14,
    ...(ORDER_BY[tab] ? { order_by: ORDER_BY[tab] } : {}),
  });
