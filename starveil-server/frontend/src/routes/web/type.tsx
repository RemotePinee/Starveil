import { createRoute } from '@tanstack/react-router';
import { validateCatalogSearch } from '@/features/catalog/searchParams';
import { catalogRoute } from './catalog';

export const typeRoute = createRoute({
  getParentRoute: () => catalogRoute,
  path: '/type/$typeId',
  validateSearch: validateCatalogSearch,
});
