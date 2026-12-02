import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useRouterState } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { DownloadSimple, Robot, SignOut } from '@phosphor-icons/react';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { logout } from '@/lib/api';
import { RunStatus } from './RunStatus';
import { ThemeToggle } from './ThemeToggle';
import { AdminAssistantDialog } from '@/features/assistant/AdminAssistantDialog';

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
      { to: '/home/blocks', label: '首页栏目' },
      { to: '/home/featured', label: '编辑精选' },
      { to: '/home/hot', label: '热度榜' },
      { to: '/home/guess', label: '猜你喜欢' },
      { to: '/topics', label: '专题' },
      { to: '/trailer', label: '新片预告' },
    ],
  },
  {
    label: '内容',
    items: [
      { to: '/content', label: '片库' },
      { to: '/categories', label: '分类' },
      { to: '/backdrop', label: '横版海报' },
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
      { to: '/refunds', label: '退款管理' },
      { to: '/reconcile', label: '对账差异' },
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
      { to: '/plans', label: '会员套餐' },
      { to: '/tasks', label: '积分与任务' },
      { to: '/players', label: '播放器' },
    ],
  },
  {
    label: '系统',
    items: [
      { to: '/collect', label: '采集' },
      { to: '/collect/logs', label: '采集日志' },
      { to: '/collect/merge', label: '多源归并' },
      { to: '/sources', label: '采集源' },
      { to: '/cron', label: '定时任务' },
      { to: '/release', label: '版本' },
      { to: '/adminusers', label: '管理员' },
      { to: '/settings', label: '设置' },
    ],
  },
];

export function TopNav() {
  const confirm = useConfirm();
  const queryClient = useQueryClient();
  const [open, setOpen] = useState<string | null>(null);
  const [assistantOpen, setAssistantOpen] = useState(false);

  const navRef = useRef<HTMLElement | null>(null);
  const navigate = useNavigate();

  // /assistant 深链重定向到 /?assistant=1，这里读到就自动打开浮层并清掉标记
  const wantAssistant = useRouterState({
    select: (s) => (s.location.search as { assistant?: number } | undefined)?.assistant,
  });
  useEffect(() => {
    if (wantAssistant !== 1) return;
    setAssistantOpen(true);
    void navigate({ to: '/', search: {}, replace: true });
  }, [wantAssistant, navigate]);
  const [signingOut, setSigningOut] = useState(false);
  /*
   * 注意：这里拿到的 pathname **带 basepath**（形如 `/admin/home`），
   * 而路由表里写的是 `/home`。直接拿它去比 `to="/"` 永远不相等，
   * 表现就是顶栏没有任何一项是选中态。先剥掉前缀再比较。
   */
  const rawPathname = useRouterState({ select: (s) => s.location.pathname });
  const pathname = rawPathname.replace(/^\/admin(?=\/|$)/, '') || '/';

  /*
   * 退出登录：先二次确认再吊销会话。
   * 后台原来没有任何退出入口——共用电脑上换个运营就得清 cookie 才能换账号。
   */
  async function signOut() {
    const ok = await confirm({
      title: '退出登录？',
      body: '当前页未保存的修改会丢失。',
      okText: '退出',
      danger: true,
    });
    if (!ok) return;
    setSigningOut(true);
    try {
      await logout();
    } catch {
      // 会话可能已经失效：无论后端结果如何都回登录页
    } finally {
      queryClient.clear();
      setSigningOut(false);
      await navigate({ to: '/login', search: { next: '/', reason: '' } });
    }
  }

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
    <header className="flex h-(--sf-topbar-height) shrink-0 items-center gap-2.5 lg:gap-4">
      {/* Logo 区：字放大一档，Starveil 上挂一层扫光（见 controls.css 的 .logo-shine） */}
      {/* header 是 items-center，而 logo 字（text-2xl）比导航（text-sm）大得多，
          中心对齐会让它的底边明显低于右侧导航。这里上提 2px，让两者的视觉底线齐平。 */}
      <div className="flex shrink-0 -translate-y-1 items-center gap-2 whitespace-nowrap lg:gap-2.5">
        <b className="logo-shine text-xl font-bold leading-none tracking-tight lg:text-2xl">Starveil</b>
        {/* OPS 更小，再单独上提 1px，和 Starveil 的视觉中线对齐；<1024px 隐藏给导航让位 */}
        <span className="relative -top-px hidden font-mono text-mini font-bold tracking-[0.24em] text-fg3 lg:inline">
          OPS
        </span>
      </div>

      <nav ref={navRef} className="flex shrink-0 items-center gap-2.5 md:gap-3 lg:ml-2 lg:gap-4" aria-label="主导航">
        <Link
          to="/"
          activeOptions={{ exact: true }}
          className={`shrink-0 whitespace-nowrap text-sm font-semibold transition-colors ${
            pathname === '/' ? 'text-fg' : 'text-fg3 hover:text-fg2'
          }`}
        >
          概览
        </Link>

        {GROUPS.map((group) => {
          const isOpen = open === group.label;
          return (
            <div key={group.label} className="relative shrink-0">
              <button
                type="button"
                aria-expanded={isOpen}
                aria-haspopup="menu"
                onClick={() => setOpen(isOpen ? null : group.label)}
                /*
                 * 两个条件都要看：下拉展开时高亮，或者当前路由落在这一组里时也高亮
                 * —— 之前只判断 isOpen，所以在「首页装修」页时顶栏没有任何一项是选中的。
                 */
                className={`whitespace-nowrap text-sm font-semibold transition-colors ${
                  isOpen || group.items.some((item) => pathname.startsWith(item.to))
                    ? 'text-fg'
                    : 'text-fg3 hover:text-fg2'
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

      {/* 右侧三件收成一组：<768px 窄屏才收成圆形图标，>=768px 保持文字胶囊 */}
      <div className="ml-auto flex shrink-0 items-center gap-1.5 whitespace-nowrap md:gap-2">
        {/* 长任务状态：只在补图 / 采集真的在跑时出现，切到别的页面也看得见 */}
        <RunStatus />
        <ThemeToggle />
        <button
          type="button"
          onClick={() => setAssistantOpen(true)}
          aria-label="AI 助手"
          title="AI 助手"
          className="grid h-7 w-7 shrink-0 place-items-center rounded-pill bg-tile2 text-sm font-semibold text-fg2 transition-colors hover:bg-tile3 hover:text-fg md:flex md:w-auto md:items-center md:gap-1 md:px-2.5"
        >
          <Robot className="h-3.5 w-3.5 shrink-0 md:hidden" aria-hidden />
          <span className="hidden md:inline">助手</span>
        </button>
        <Link
          to="/collect"
          aria-label="采集"
          title="采集"
          className="grid h-7 w-7 shrink-0 place-items-center rounded-pill bg-lime text-sm font-bold leading-7 text-ink md:block md:w-auto md:px-3"
        >
          <DownloadSimple className="h-3.5 w-3.5 shrink-0 md:hidden" weight="bold" aria-hidden />
          <span className="hidden md:inline">采集</span>
        </Link>
        <button
          type="button"
          disabled={signingOut}
          onClick={() => void signOut()}
          aria-label="退出登录"
          title="退出登录"
          className="grid h-7 w-7 shrink-0 place-items-center rounded-pill bg-tile2 text-sm font-semibold text-fg2 transition-colors hover:bg-tile3 hover:text-tomato disabled:opacity-40 md:block md:w-auto md:px-3"
        >
          <SignOut className="h-3.5 w-3.5 shrink-0 md:hidden" aria-hidden />
          <span className="hidden md:inline">{signingOut ? '退出中…' : '退出'}</span>
        </button>
      </div>

      <AdminAssistantDialog open={assistantOpen} onClose={() => setAssistantOpen(false)} />
    </header>
  );
}
