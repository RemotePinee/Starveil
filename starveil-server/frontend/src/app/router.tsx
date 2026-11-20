import { createRouter } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';
import { homeRoute } from '@/routes/web/home';
import { searchRoute } from '@/routes/web/search';
import { rankRoute } from '@/routes/web/rank';
import { filterRoute } from '@/routes/web/filter';
import { typeRoute } from '@/routes/web/type';
import { aboutRoute } from '@/routes/web/about';
import { loginRoute } from '@/routes/web/login';
import { meRoute } from '@/routes/web/me';
import { favoritesRoute } from '@/routes/web/favorites';
import { historyRoute } from '@/routes/web/history';
import { vipRoute } from '@/routes/web/vip';
import { cardRoute } from '@/routes/web/card';
import { ordersRoute } from '@/routes/web/orders';
import { withdrawRoute } from '@/routes/web/withdraw';
import { topicsRoute } from '@/routes/web/topics';
import { topicRoute } from '@/routes/web/topic';
import { liveRoute } from '@/routes/web/live';
import { messagesRoute } from '@/routes/web/messages';
import { feedbackRoute } from '@/routes/web/feedback';
import { termsRoute } from '@/routes/web/terms';
import { shortplayRoute } from '@/routes/web/shortplay';
import { shortplayDetailRoute } from '@/routes/web/shortplayDetail';
import { registerRoute } from '@/routes/web/register';
import { findpassRoute } from '@/routes/web/findpass';
import { pointsRoute } from '@/routes/web/points';
import { watchRoute } from '@/routes/web/watch';

const routeTree = rootRoute.addChildren([
  homeRoute,
  searchRoute,
  filterRoute,
  typeRoute,
  rankRoute,
  aboutRoute,
  loginRoute,
  registerRoute,
  findpassRoute,
  meRoute,
  favoritesRoute,
  historyRoute,
  pointsRoute,
  vipRoute,
  cardRoute,
  ordersRoute,
  withdrawRoute,
  topicsRoute,
  topicRoute,
  liveRoute,
  messagesRoute,
  feedbackRoute,
  termsRoute,
  shortplayRoute,
  shortplayDetailRoute,
  watchRoute,
]);

export const router = createRouter({
  routeTree,
  defaultPreload: 'intent',
  scrollRestoration: true,
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
