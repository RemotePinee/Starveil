import { createRoute } from '@tanstack/react-router';
import { validateCatalogSearch } from '@/features/catalog/searchParams';
import { catalogRoute } from './catalog';

export const filterRoute = createRoute({
  getParentRoute: () => catalogRoute,
  path: '/filter',
  validateSearch: validateCatalogSearch,
});
