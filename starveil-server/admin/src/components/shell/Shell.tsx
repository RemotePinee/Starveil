import { Outlet, useRouterState } from '@tanstack/react-router';
import { FooterStrip } from './FooterStrip';
import { TopNav } from './TopNav';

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
    <div className="app">
      <TopNav />
      <Outlet />
      <FooterStrip />
    </div>
  );
}
