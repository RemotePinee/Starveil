import { api } from '@/shared/api/client';
import type { LivePage } from '@/shared/api/types';

export const fetchLive = (group: string) =>
  api.get<LivePage>('v1.zhibo', { limit: 60, group: group || undefined });
