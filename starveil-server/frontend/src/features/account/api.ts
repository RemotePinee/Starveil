import { api } from '@/shared/api/client';
import type { Favorite, Page } from '@/shared/api/types';

export const fetchFavorites = (page: number, limit: number) =>
  api.get<Page<Favorite>>('v1.user/favs', { page, limit, ulog_type: 2 });

export const removeFavorites = (ids: number[]) =>
  api.del<null>('v1.user/ulog', { ids: ids.join(','), type: 2 });
