import { Outlet, useLocation } from '@tanstack/react-router';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';

export function WebLayout() {
  const location = useLocation();
  // 登录/注册/找回密码是独立入口：不要顶栏/页脚，避免在认证时还能看到上一页的账户态。
  if (['/login', '/register', '/findpass'].includes(location.pathname)) return <Outlet />;

  return (
    <div className="flex min-h-dvh flex-col bg-canvas">
      <SiteHeader />
      <main className="flex-1">
        <Outlet />
      </main>
      <SiteFooter />
    </div>
  );
}
