import { api } from '@/shared/api/client';
import type { RankCatalog } from '@/shared/api/types';

export const fetchRankCatalog = () => api.get<RankCatalog>('v1.vod/vodPhbAll');
