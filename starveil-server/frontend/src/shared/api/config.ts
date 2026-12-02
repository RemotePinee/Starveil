import { useQuery } from '@tanstack/react-query';
import { api } from './client';
import type { Site, Startup } from './types';

/** 站点名/SEO 与启动配置是全局只读数据，首页、页头、页脚共用同一份缓存。 */
export const configKeys = {
  all: ['config'] as const,
  site: () => [...configKeys.all, 'site'] as const,
  startup: () => [...configKeys.all, 'startup'] as const,
};

const shared = {
  staleTime: 5 * 60 * 1000,
  retry: 1,
  refetchOnWindowFocus: false,
} as const;

export const fetchSite = () => api.get<Site>('v1.main/site');
export const fetchStartup = () => api.get<Startup>('v1.main/startup');

export function useSite() {
  return useQuery({ queryKey: configKeys.site(), queryFn: fetchSite, ...shared });
}

export function useSiteName(fallback = 'Starveil'): string {
  const site = useSite();
  return site.data?.name?.trim() || fallback;
}

export function useStartup() {
  return useQuery({ queryKey: configKeys.startup(), queryFn: fetchStartup, ...shared });
}
