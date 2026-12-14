import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import { Moon, SidebarSimple, Sun, UserCircle, X, Bell } from '@phosphor-icons/react';
import { useQuery } from '@tanstack/react-query';
import { useSession } from '@/shared/api/auth';
import { useSite } from '@/shared/api/config';
import { fetchPushCount } from '@/shared/api/push';
import { useTheme } from '@/shared/theme/ThemeProvider';
import { cn } from '@/shared/lib/cn';
import { safeExternalHref } from '@/shared/lib/format';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';
import { AnimatedNumber } from '@/shared/ui/AnimatedNumber';
import { UserAvatar } from '@/shared/ui/UserAvatar';
import brandLogo from '@/assets/starveil-mark-transparent.png';
import { HeaderAppDownload } from './HeaderAppDownload';
import { HeaderSearch } from './HeaderSearch';

const NAV = [
  { to: '/', label: '首页' },
  { to: '/filter', label: '片库' },
  { to: '/rank', label: '榜单' },
  { to: '/shortplay', label: '短剧' },
  { to: '/topic', label: '专题' },
] as const;

const DRAWER_NAV = [
  ...NAV,
  { to: '/me', label: '我的' },
  { to: '/about', label: '关于' },
] as const;

/** 顶栏：76px，全站透明起步；滚动 10px 后切毛玻璃。 */
export function SiteHeader() {
  const site = useSite();
  const session = useSession();
  const location = useLocation();
  const { resolved, toggle } = useTheme();
  const [menuOpen, setMenuOpen] = useState(false);
  const [scrolled, setScrolled] = useState(false);
  const [routeChanging, setRouteChanging] = useState(false);
  const previousPath = useRef(location.pathname);
  const drawerCloseRef = useRef<HTMLButtonElement>(null);
  const menuTriggerRef = useRef<HTMLButtonElement>(null);
  const name = site.data?.name?.trim() || 'STARVEIL';
  const configuredLogo = safeExternalHref(site.data?.logo || '');
  const logoSrc = configuredLogo || brandLogo;
  const user = session.data;
  const push = useQuery({
    queryKey: ['messages', 'push'],
    queryFn: fetchPushCount,
    enabled: Boolean(user),
    staleTime: 30 * 1000,
    refetchInterval: 60 * 1000,
    meta: { silent: true },
    retry: 1,
  });
  const unread = push.data?.count ?? 0;
  const solid = location.pathname !== '/' || scrolled;
  const activeNavKey =
    location.pathname === '/'
      ? '/'
      : (NAV.slice(1).find(
          (item) => location.pathname === item.to || location.pathname.startsWith(`${item.to}/`),
        )?.to ?? null);
  const { containerRef: navRef, indicatorRef: navIndicatorRef } = useSlidingIndicator<HTMLElement>(
    activeNavKey,
    { mode: 'underline' },
  );

  /*
   * 路由切换时顶栏的 solid 值会从 true 变成 false（进入首页）或反过来。
   * 如果仍走 0.3s transition，用户会先看到上一页的半透明背景再淡出，像闪了一下。
   * 这一帧关掉 transition；滚动引起的毛玻璃渐变仍然保留。
   */
  useLayoutEffect(() => {
    if (previousPath.current === location.pathname) return;
    previousPath.current = location.pathname;
    setRouteChanging(true);
    const frame = window.requestAnimationFrame(() => setRouteChanging(false));
    return () => window.cancelAnimationFrame(frame);
  }, [location.pathname]);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 10);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  useEffect(() => {
    setMenuOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    document.body.style.overflow = menuOpen ? 'hidden' : '';
    if (!menuOpen) return;
    drawerCloseRef.current?.focus();
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        setMenuOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.body.style.overflow = '';
      window.removeEventListener('keydown', onKeyDown);
      menuTriggerRef.current?.focus();
    };
  }, [menuOpen]);

  return (
    <>
      <header className={cn('sf-head', solid && 'is-scrolled', routeChanging && 'is-route-changing')}>
        <div className="sf-head-inner">
          <button
            ref={menuTriggerRef}
            type="button"
            onClick={() => setMenuOpen(true)}
            aria-label="打开菜单"
            aria-expanded={menuOpen}
            className="sf-icon-btn sf-mobile-menu mr-3"
          >
            <SidebarSimple className="size-5" weight="bold" aria-hidden />
          </button>

          <Link to="/" className="sf-logo" aria-label={`${name} 首页`}>
            {configuredLogo ? (
              <img src={logoSrc} alt={name} className="sf-site-logo" />
            ) : (
              <>
                <span className="sf-logo-mark">
                  <img src={brandLogo} alt="" aria-hidden />
                </span>
                <span className="sf-logo-word">{name}</span>
              </>
            )}
          </Link>

          <nav ref={navRef} className="sf-nav" aria-label="主导航">
            {NAV.map((item) => (
              <Link
                key={item.to}
                to={item.to}
                data-slide-key={item.to}
                activeOptions={item.to === '/' ? { exact: true } : undefined}
                activeProps={{ 'data-status': 'active' }}
              >
                {item.label}
              </Link>
            ))}
            <span ref={navIndicatorRef} className="sf-nav-indicator" aria-hidden />
          </nav>

          <div className="sf-head-actions">
            <HeaderSearch />
            <HeaderAppDownload />
            <button
              type="button"
              onClick={toggle}
              aria-label={resolved === 'dark' ? '切换到浅色' : '切换到深色'}
              className="sf-icon-btn sf-theme-btn"
            >
              {resolved === 'dark' ? <Sun className="size-5" aria-hidden /> : <Moon className="size-5" aria-hidden />}
            </button>

            {user ? (
              <>
                <Link to="/me/messages" aria-label="消息" className="sf-icon-btn sf-message-btn relative">
                  <Bell className="size-5" aria-hidden />
                  {unread > 0 ? (
                    <span className="absolute right-0 top-1.5 grid h-4 min-w-4 place-items-center rounded-pill bg-accent px-1 text-[0.5625rem] font-semibold leading-none text-on-accent">
                      {unread > 99 ? '99+' : <AnimatedNumber value={unread} />}
                    </span>
                  ) : null}
                </Link>
                <Link to="/me" aria-label="个人中心" className="sf-icon-btn sf-user-btn">
                  <UserAvatar
                    src={user.user_portrait_thumb || user.user_portrait}
                    className="size-6"
                  />
                </Link>
              </>
            ) : session.isLoading ? (
              <span className="size-6 rounded-full bg-overlay/70" aria-hidden />
            ) : (
              <Link
                to="/login"
                search={{ redirect: location.pathname }}
                aria-label="登录"
                className="sf-icon-btn sf-user-btn"
              >
                <UserCircle className="size-5" aria-hidden />
              </Link>
            )}
          </div>
        </div>
      </header>


      {menuOpen ? (
        <div className="fixed inset-0 z-[1000] lg:hidden" role="dialog" aria-modal="true" aria-label="站点菜单">
          <button
            type="button"
            aria-label="关闭菜单"
            onClick={() => setMenuOpen(false)}
            className="absolute inset-0 bg-cinema/72 backdrop-blur-md"
          />
          <div className="mobile-drawer">
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-2.5">
                {configuredLogo ? (
                  <img src={logoSrc} alt={name} className="sf-site-logo is-drawer" />
                ) : (
                  <>
                    <span className="grid size-8 place-items-center overflow-hidden rounded-pill bg-cinema">
                      <img src={brandLogo} alt="" aria-hidden className="size-6 bg-transparent object-contain" />
                    </span>
                    <span className="font-display text-sm font-bold tracking-[0.18em] text-primary">{name}</span>
                  </>
                )}
              </span>
              <button
                ref={drawerCloseRef}
                type="button"
                onClick={() => setMenuOpen(false)}
                aria-label="关闭菜单"
                className="mobile-drawer-close"
              >
                <X className="size-4" aria-hidden />
              </button>
            </div>

            <p className="mobile-drawer-label">导航</p>
            <nav className="mt-2 flex flex-col" aria-label="移动导航">
              {DRAWER_NAV.map((item, index) => (
                <Link
                  key={item.to}
                  to={item.to}
                  activeOptions={item.to === '/' ? { exact: true } : undefined}
                  className="mobile-drawer-link"
                  activeProps={{ 'data-status': 'active' }}
                >
                  <span className="mobile-drawer-link-label">
                    {item.label}
                  </span>
                  <span className="mobile-drawer-index">0{index + 1}</span>
                </Link>
              ))}
            </nav>

            <div className="mt-auto flex items-center gap-2.5 pt-8">
              <button type="button" onClick={toggle} className="mobile-drawer-theme">
                {resolved === 'dark' ? <Sun className="size-4" aria-hidden /> : <Moon className="size-4" aria-hidden />}
                {resolved === 'dark' ? '浅色' : '深色'}
              </button>
              {user ? (
                <Link to="/me" className="mobile-drawer-login">
                  个人中心
                </Link>
              ) : (
                <Link to="/login" search={{ redirect: location.pathname }} className="mobile-drawer-login">
                  登录
                </Link>
              )}
            </div>
          </div>
        </div>
      ) : null}
    </>
  );
}
