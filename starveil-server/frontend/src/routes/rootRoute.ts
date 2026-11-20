import { createRootRoute } from '@tanstack/react-router';
import { WebLayout } from '@/shared/layout/WebLayout';
import { NotFound, RouteError } from './RouteStates';

export const rootRoute = createRootRoute({
  component: WebLayout,
  notFoundComponent: NotFound,
  errorComponent: RouteError,
});
