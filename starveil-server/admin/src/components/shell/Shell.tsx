import { Outlet, useRouterState } from '@tanstack/react-router';
import { FooterStrip } from './FooterStrip';
import { TopNav } from './TopNav';
import { TopProgress } from '@/components/ui/TopProgress';

/**
 * 应用外壳：`.app` 纵向三段——顶栏、内容区、底部状态条。
 *
 * 登录页是独立页面（/login），不套外壳：否则会出现"登录框下面还挂着导航和
 * 状态条"的割裂感，也会让未登录时仍然命中后台接口。
 */
export function Shell() {
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  if (pathname === '/login') {
    return <Outlet />;
  }

  return (
    <div className="flex h-full min-h-0 flex-col gap-[var(--sf-space-3)] px-[var(--sf-space-5)] pt-[var(--sf-space-4)] pb-[var(--sf-space-2)]">
      {/* 全局请求进度条：挂一次，所有页面的 query 自动驱动，页面侧不用上报 */}
      <TopProgress />
      <TopNav />
      <Outlet />
      <FooterStrip />
    </div>
  );
}
