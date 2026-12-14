import { useIsFetching } from '@tanstack/react-query';
import { useRouterState } from '@tanstack/react-router';
import { useSyncExternalStore } from 'react';
import { getInFlight, subscribeInFlight } from '@/lib/api';

/**
 * 顶部请求进度条。
 *
 * 全局只挂一次（在 Shell 里），数据来自两处：
 * 1. `api.get/post` 的在飞计数 —— 覆盖所有手工取数的页面（后台占多数）
 * 2. react-query 的 `useIsFetching` —— 覆盖走 query 的页面
 *
 * 两处都要读：只读 useIsFetching 的话，17 个页面里只有 4 个会让条动；
 * 只读 api 计数的话，react-query 的重试与轮询不会体现在条上。
 *
 * 为什么不是 nprogress 那种"假装到 90% 再卡住"：
 * 后台请求多是百毫秒级，真实进度不可知；这里只在前 2 秒推到 92%，
 * 完成即淡出，不做虚假的百分比承诺。
 *
 * 放在 fixed 顶部而不是页头内：它属于全局状态，滚动时也该可见。
 */
export function TopProgress() {
  /*
   * 只数"用户发起的"请求：轮询类 query 带 meta.silent，不参与。
   * 否则概览页空闲时 20 秒一次、页脚 60 秒一次，条自己闪个不停。
   */
  const querying = useIsFetching({
    type: 'active',
    predicate: (q) => q.meta?.silent !== true,
  });
  const inflight = useSyncExternalStore(subscribeInFlight, getInFlight, () => 0);
  /*
   * 路由切换也走这条条，不再另画一套加载态：
   * 后台已经有全局顶部进度条，页面里再出一条细线/骨架就是同一件事的两个指示器，
   * 用户会看到"两条一起动"。所以这里把 router 的导航中状态并进来，全局只有一个。
   */
  const routing = useRouterState({ select: (s) => s.isLoading });
  const active = querying > 0 || inflight > 0 || routing;

  return (
    <div
      aria-hidden
      className={`pointer-events-none fixed inset-x-0 top-0 z-[60] h-0.5 transition-opacity duration-200 ${
        active ? 'opacity-100' : 'opacity-0'
      }`}
    >
      {/*
        只在请求进行中挂动画类：请求结束后保持淡出，不重新从 0 开始长。
        否则连续请求时条会一次次归零，看着像卡顿。
      */}
      <div className={`h-full bg-lime ${active ? 'anim-progress' : ''}`} />
    </div>
  );
}
