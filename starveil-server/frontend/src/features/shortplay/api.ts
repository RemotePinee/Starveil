import { api } from '@/shared/api/client';
import type { VodDetail } from '@/shared/api/types';

export const fetchShortPlayDetail = (id: number) =>
  api.get<VodDetail>('v1.vod/detail', { vod_id: id, rel_limit: 16 });
