import { createRouter } from '@tanstack/react-router';
import { queryClient } from './queryClient';
import { rootRoute } from '@/routes/rootRoute';
import { homeRoute } from '@/routes/web/home';
import { rankRoute } from '@/routes/web/rank';
import { detailRoute } from '@/routes/web/detail';
import { catalogRoute } from '@/routes/web/catalog';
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
import { vodAliasRoute } from '@/routes/web/vodAlias';
import { playAliasRoute } from '@/routes/web/playAlias';
import { assistantRoute } from '@/routes/web/assistant';
import { searchRoute } from '@/routes/web/search';

const routeTree = rootRoute.addChildren([
  homeRoute,
  catalogRoute.addChildren([filterRoute, typeRoute]),
  rankRoute,
  detailRoute,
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
  // 对外别名：助手卡片/外链用短路径，旧路由保留为 canonical
  vodAliasRoute,
  playAliasRoute,
  assistantRoute,
  searchRoute,
]);

export const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadDelay: 100,
  defaultStaleTime: 60_000,
  defaultPreloadStaleTime: 60_000,
  scrollRestoration: true,
  // 刷新/回退直接落到上次位置；逐帧滚过整页会把海报解码卡顿放大成掉帧。
  scrollRestorationBehavior: 'instant',
});

// 首屏渲染闲置后通过 router.loadRouteChunk 预热顶栏高频轻量路由块：
// 直接填好 lazyRouteComponent 内部组件缓存并清掉 preload 标记，
// 避免首次点击仍需走异步 chunk 等待；重依赖页面（播放/着色器/助手）绝不预热。
if (typeof window !== 'undefined') {
  const warmBrowseChunks = () => {
    for (const route of [catalogRoute, rankRoute, shortplayRoute, topicsRoute, detailRoute]) {
      void router.loadRouteChunk(route);
    }
  };
  if (typeof window.requestIdleCallback === 'function') {
    window.requestIdleCallback(warmBrowseChunks, { timeout: 1500 });
  } else {
    window.setTimeout(warmBrowseChunks, 900);
  }
}

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
