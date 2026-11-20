import { Link, useLocation } from '@tanstack/react-router';
import { MagnifyingGlass, Moon, Sun } from '@phosphor-icons/react';
import { useSession } from '@/shared/api/auth';
import { useSite } from '@/shared/api/config';
import { useTheme } from '@/shared/theme/ThemeProvider';

const NAV = [
  { to: '/', label: '首页' },
  { to: '/filter', label: '片库' },
  { to: '/rank', label: '榜单' },
  { to: '/shortplay', label: '短剧' },
  { to: '/topic', label: '专题' },
  { to: '/live', label: '直播' },
  { to: '/search', label: '搜索' },
  { to: '/about', label: '关于' },
] as const;

export function SiteHeader() {
  const site = useSite();
  const session = useSession();
  const location = useLocation();
  const { resolved, toggle } = useTheme();
  const name = site.data?.name || 'STARVEIL';
  const user = session.data;

  return (
    <header className="fixed inset-x-0 top-0 z-40 border-b border-ink-700/60 bg-page/80 backdrop-blur-xl">
      <div className="mx-auto flex h-18 w-full max-w-7xl items-center gap-6 px-page">
        <Link to="/" className="group flex shrink-0 items-baseline gap-1.5" aria-label={`${name} 首页`}>
          <span className="text-lg font-semibold tracking-[0.16em] text-ink-50">{name.toUpperCase()}</span>
          <span className="size-1.5 rounded-pill bg-aqua transition group-hover:scale-125" aria-hidden />
        </Link>

        <nav className="hidden items-center gap-1 md:flex" aria-label="主导航">
          {NAV.map((item) => (
            <Link
              key={item.to}
              to={item.to}
              activeOptions={item.to === '/' ? { exact: true } : undefined}
              className="rounded-pill px-3 py-2 text-kicker text-ink-300 transition hover:text-ink-50"
              activeProps={{ className: 'text-ink-50' }}
            >
              {item.label}
            </Link>
          ))}
        </nav>

        <div className="ml-auto flex items-center gap-2">
          <button
            type="button"
            onClick={toggle}
            aria-label={resolved === 'dark' ? '切换到浅色' : '切换到深色'}
            className="grid size-9 place-items-center rounded-pill border border-ink-600 bg-ink-900/60 text-ink-300 transition hover:border-aqua hover:text-ink-50"
          >
            {resolved === 'dark' ? <Sun className="size-4" aria-hidden /> : <Moon className="size-4" aria-hidden />}
          </button>
          <Link
            to="/search"
            className="inline-flex items-center gap-2 rounded-pill border border-ink-600 bg-ink-900/60 px-3 py-2 text-kicker text-ink-300 transition hover:border-aqua hover:text-ink-50 md:px-4"
            aria-label="搜索"
          >
            <MagnifyingGlass className="size-4" aria-hidden />
            <span className="hidden md:inline">搜索片名</span>
          </Link>

          {user ? (
            <Link
              to="/me"
              className="inline-flex items-center gap-2 rounded-pill border border-ink-600 bg-ink-900/60 py-1.5 pl-1.5 pr-3 text-kicker text-ink-100 transition hover:border-aqua"
              aria-label="个人中心"
            >
              <span className="grid size-6 place-items-center rounded-pill bg-aqua text-micro font-semibold text-void">
                {(user.user_nick_name || user.user_name).slice(0, 1)}
              </span>
              <span className="hidden max-w-24 truncate md:inline">
                {user.user_nick_name || user.user_name}
              </span>
            </Link>
          ) : session.isLoading ? (
            <span className="size-8 animate-pulse rounded-pill bg-ink-800" aria-hidden />
          ) : (
            <Link
              to="/login"
              search={{ redirect: location.pathname }}
              className="rounded-pill bg-aqua px-4 py-2 text-kicker font-semibold text-void transition hover:bg-aqua-soft"
            >
              登录
            </Link>
          )}
        </div>
      </div>

      <nav className="flex items-center gap-1 overflow-x-auto px-page pb-2 md:hidden" aria-label="移动导航">
        {NAV.map((item) => (
          <Link
            key={item.to}
            to={item.to}
            activeOptions={item.to === '/' ? { exact: true } : undefined}
            className="shrink-0 rounded-pill px-3 py-1.5 text-micro text-ink-300"
            activeProps={{ className: 'bg-ink-800 text-ink-50' }}
          >
            {item.label}
          </Link>
        ))}
      </nav>
    </header>
  );
}
