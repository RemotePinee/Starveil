import { api } from '@/shared/api/client';
import type { Page, VodItem, VodType } from '@/shared/api/types';
import type { CatalogSearch } from './searchParams';

export type CatalogRequest = Omit<CatalogSearch, 'page'> & {
  type?: number;
  page?: number;
  limit?: number;
};

export const fetchVodTypes = () => api.get<{ list: VodType[] }>('v1.vod/types');

export function fetchCatalog(params: CatalogRequest, signal?: AbortSignal) {
  return api.get<Page<VodItem>>('v1.vod', params, signal);
}
