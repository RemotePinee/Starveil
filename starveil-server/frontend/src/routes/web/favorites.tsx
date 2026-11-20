import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const favoritesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/favs',
  component: lazyRouteComponent(() => import('@/features/account/FavoritesPage'), 'FavoritesPage'),
});
