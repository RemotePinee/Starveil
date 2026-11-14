import { Link } from '@tanstack/react-router';
import { ThemeToggle } from './ThemeToggle';

/**
 * 顶栏：品牌字标 + 横向导航 + 右侧操作。
 * 与拍板稿一致——没有侧栏，导航是横排文字，选中项用 2px 青柠下划线。
 */
const NAV = [
  { to: '/', label: '总览' },
  { to: '/collect', label: '采集' },
  { to: '/content', label: '片库' },
  { to: '/home', label: '编排' },
  { to: '/orders', label: '订单' },
];

export function TopNav() {
  return (
    <header className="flex h-(--sf-topbar-height) shrink-0 items-center gap-4">
      <div className="flex items-baseline gap-2">
        <b className="text-lg font-bold tracking-tight">Starveil</b>
        <span className="font-mono text-xs font-bold tracking-[0.22em] text-fg3">OPS</span>
      </div>

      <nav className="ml-2 flex items-center gap-4" aria-label="主导航">
        {NAV.map((item) => (
          <Link
            key={item.to}
            to={item.to}
            activeOptions={{ exact: item.to === '/' }}
            className="relative text-sm font-semibold text-fg3 transition-colors duration-150 hover:text-fg2
                       data-[status=active]:text-fg data-[status=active]:after:absolute data-[status=active]:after:inset-x-0
                       data-[status=active]:after:-bottom-1 data-[status=active]:after:h-0.5 data-[status=active]:after:bg-lime
                       data-[status=active]:after:content-['']"
          >
            {item.label}
          </Link>
        ))}
      </nav>

      <div className="flex-1" />

      <ThemeToggle />
      <button
        type="button"
        className="h-7 rounded-pill bg-tile px-3 text-sm font-bold text-fg2 transition-colors duration-150 hover:bg-tile2 hover:text-fg"
      >
        导出
      </button>
      <button
        type="button"
        className="h-7 rounded-pill bg-lime px-3 text-sm font-bold text-ink"
      >
        采集
      </button>
    </header>
  );
}
