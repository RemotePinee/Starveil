import { useEffect, useRef, useState } from 'react';
import { Link, useRouterState } from '@tanstack/react-router';
import { ThemeToggle } from './ThemeToggle';

/**
 * 顶栏：品牌字标 + 分组导航 + 右侧操作。
 *
 * 下拉用受控状态而不是 <details>：原生 details 点外部不会收起，
 * 只有再点一次标题才关，这在运营后台很别扭。这里统一处理：
 *   - 点外部关闭
 *   - 选中任意菜单项后关闭
 *   - 路由变化后关闭
 *   - Esc 关闭
 */
type NavGroup = { label: string; items: { to: string; label: string }[] };

const GROUPS: NavGroup[] = [
  {
    label: '首页装修',
    items: [
      { to: '/home', label: '编排' },
      { to: '/home/banners', label: '轮播' },
      { to: '/home/links', label: '快捷入口' },
      { to: '/home/blocks', label: '专区' },
      { to: '/home/featured', label: '编辑精选' },
      { to: '/home/hot', label: '热度榜' },
      { to: '/home/guess', label: '猜你喜欢' },
    ],
  },
  {
    label: '内容',
    items: [
      { to: '/content', label: '片库' },
      { to: '/categories', label: '分类' },
      { to: '/topics', label: '专题' },
      { to: '/live', label: '直播' },
      { to: '/livegroups', label: '直播分组' },
      { to: '/push', label: '消息推送' },
      { to: '/danmaku', label: '弹幕库' },
      { to: '/comments', label: '评论审核' },
      { to: '/gbook', label: '留言审核' },
    ],
  },
  {
    label: '交易',
    items: [
      { to: '/orders', label: '订单' },
      { to: '/withdraw', label: '提现审核' },
      { to: '/cards', label: '卡密' },
      { to: '/pay', label: '支付渠道' },
    ],
  },
  {
    label: '用户',
    items: [
      { to: '/users', label: '用户管理' },
      { to: '/groups', label: '会员组' },
    ],
  },
  {
    label: '系统',
    items: [
      { to: '/collect', label: '采集' },
      { to: '/sources', label: '采集源' },
      { to: '/cron', label: '定时任务' },
      { to: '/release', label: '版本' },
      { to: '/adminusers', label: '管理员' },
      { to: '/settings', label: '设置' },
    ],
  },
];

export function TopNav() {
  const [open, setOpen] = useState<string | null>(null);
  const navRef = useRef<HTMLElement | null>(null);
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  // 路由变了就收起
  useEffect(() => {
    setOpen(null);
  }, [pathname]);

  // 点外部 / Esc 收起
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (navRef.current && !navRef.current.contains(e.target as Node)) setOpen(null);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(null);
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  return (
    <header className="flex h-(--sf-topbar-height) shrink-0 items-center gap-4">
      <div className="flex items-baseline gap-2">
        <b className="text-lg font-bold tracking-tight">Starveil</b>
        <span className="font-mono text-xs font-bold tracking-[0.22em] text-fg3">OPS</span>
      </div>

      <nav ref={navRef} className="ml-2 flex items-center gap-4" aria-label="主导航">
        <Link to="/" activeOptions={{ exact: true }} className="text-sm font-semibold text-fg3 hover:text-fg2">
          概览
        </Link>

        {GROUPS.map((group) => {
          const isOpen = open === group.label;
          return (
            <div key={group.label} className="relative">
              <button
                type="button"
                aria-expanded={isOpen}
                aria-haspopup="menu"
                onClick={() => setOpen(isOpen ? null : group.label)}
                className={`text-sm font-semibold transition-colors ${
                  isOpen ? 'text-fg' : 'text-fg3 hover:text-fg2'
                }`}
              >
                {group.label}
              </button>
              {isOpen ? (
                <div
                  role="menu"
                  className="absolute left-0 top-7 z-30 min-w-44 rounded-control bg-tile2 p-1 shadow-xl"
                >
                  {group.items.map((item) => (
                    <Link
                      key={item.to}
                      to={item.to}
                      role="menuitem"
                      onClick={() => setOpen(null)}
                      className="block truncate rounded-chip px-2.5 py-1.5 text-sm text-fg2 hover:bg-tile2 hover:text-fg"
                      activeProps={{ className: 'text-fg bg-tile2' }}
                    >
                      {item.label}
                    </Link>
                  ))}
                </div>
              ) : null}
            </div>
          );
        })}
      </nav>

      <div className="flex-1" />

      <ThemeToggle />
      <Link to="/collect" className="h-7 rounded-pill bg-lime px-3 text-sm font-bold leading-7 text-ink">
        采集
      </Link>
    </header>
  );
}
