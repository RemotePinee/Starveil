import { useIsFetching, useIsMutating } from '@tanstack/react-query';
import { useRouterState } from '@tanstack/react-router';

/**
 * Web 顶部 AJAX 进度条。
 *
 * 三类来源合并成一条：
 * - 路由切换（TanStack Router 的 pending/loading）
 * - React Query 的取数
 * - 表单提交等 mutation
 *
 * 不用 nprogress 的假百分比：前 2 秒推到 92% 就停，完成即淡出。
 * 颜色直接用 --color-primary：浅色模式是黑色，深色模式是白色。
 */
export function TopProgress() {
  const navigating = useRouterState({
    select: (state) => state.isLoading || state.status === 'pending',
  });
  const fetching = useIsFetching({
    predicate: (query) => query.meta?.silent !== true && query.state.status !== 'success',
  });
  const mutating = useIsMutating();
  const active = navigating || fetching > 0 || mutating > 0;

  return (
    <div className={`sf-top-progress${active ? ' is-active' : ''}`} aria-hidden>
      <div className={`sf-top-progress__bar${active ? ' is-active' : ''}`} />
    </div>
  );
}
