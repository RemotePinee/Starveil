import { createRoute } from '@tanstack/react-router';
import { fetchCatalog, fetchVodTypes } from '@/features/catalog/api';
import { validateCatalogSearch } from '@/features/catalog/searchParams';
import { vodKeys } from '@/shared/api/queryKeys';
import { catalogRoute } from './catalog';

const PAGE_SIZE = 42;

export const typeRoute = createRoute({
  getParentRoute: () => catalogRoute,
  path: '/type/$typeId',
  validateSearch: validateCatalogSearch,
  loaderDeps: ({ search }) => search,
  loader: ({ context: { queryClient }, params, deps, preload }) => {
    if (!preload) return;
    const typeId = Number(params.typeId) || 0;
    const page = deps.page ?? 1;
    void queryClient.prefetchQuery({
      queryKey: vodKeys.types(),
      queryFn: fetchVodTypes,
      staleTime: 10 * 60 * 1000,
    });
    void queryClient.prefetchQuery({
      queryKey: vodKeys.list({ ...deps, type: typeId, page, limit: PAGE_SIZE }),
      queryFn: ({ signal }) => fetchCatalog({ ...deps, type: typeId, page, limit: PAGE_SIZE }, signal),
      staleTime: 2 * 60 * 1000,
    });
  },
});
