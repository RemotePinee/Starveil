import { Outlet, useLocation, useRouterState } from '@tanstack/react-router';
import { BannerAd } from '@/shared/ads/BannerAd';
import { SplashAd } from '@/shared/ads/SplashAd';
import { SiteHeader } from './SiteHeader';
import { SiteFooter } from './SiteFooter';
import { SiteMeta } from './SiteMeta';
import { TopProgress } from '@/shared/ui/TopProgress';
export function WebLayout() {
  const location = useLocation();
  /*
   * key 用 resolvedLocation：location 在导航发起时就变了，那时新页面还没提交，
   * 动画会先播在旧页面上；resolvedLocation 是路由真正切换后才更新，和内容同帧。
   */
  const routeKey = useRouterState({
    select: (s) => {
      const path = s.resolvedLocation?.pathname ?? s.location.pathname;
      // 片库全部（/filter）与按分类筛选（/type/:id）共享同一个筛选容器，切维度不重播进场动画
      if (path === '/filter' || path.startsWith('/type/')) return '/filter';
      return path;
    },
  });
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
      <div className="flex-1">
        {/* 切页入场：220ms 淡入 + 6px 上浮，只播入场（详见 page-enter 样式）；各页自带唯一 <main> 避免嵌套地标 */}
        <div key={routeKey} className="page-enter">
          <Outlet />
        </div>
      </div>
      <BannerAd />
      <SiteFooter />
    </div>
  );
}
