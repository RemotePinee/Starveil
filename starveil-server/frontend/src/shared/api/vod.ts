import { api } from './client';
import type { Page, VodItem } from './types';

export type VodQuery = {
  wd?: string;
  type?: number;
  type_ids?: string;
  class?: string;
  area?: string;
  year?: string;
  lang?: string;
  by?: string;
  page?: number;
  limit?: number;
};

export function fetchVodPage(params: VodQuery, signal?: AbortSignal) {
  return api.get<Page<VodItem>>('v1.vod', params, signal);
}
