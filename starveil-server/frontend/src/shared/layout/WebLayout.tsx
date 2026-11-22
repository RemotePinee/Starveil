import { Outlet, useLocation } from '@tanstack/react-router';
import { BannerAd } from '@/shared/ads/BannerAd';
import { SplashAd } from '@/shared/ads/SplashAd';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';
import { SiteMeta } from './SiteMeta';
import { TopProgress } from '@/shared/ui/TopProgress';

export function WebLayout() {
  const location = useLocation();
  // 登录/注册/找回密码是独立入口：不要顶栏/页脚，避免在认证时还能看到上一页的账户态。
  if (['/login', '/register', '/findpass'].includes(location.pathname)) {
    return (
      <>
        <TopProgress />
        <SiteMeta />
        <Outlet />
      </>
    );
  }

  return (
    <div className="flex min-h-dvh flex-col bg-canvas">
      <TopProgress />
      <SiteMeta />
      <SplashAd />
      <SiteHeader />
      <main className="flex-1">
        <Outlet />
      </main>
      <BannerAd />
      <SiteFooter />
    </div>
  );
}
