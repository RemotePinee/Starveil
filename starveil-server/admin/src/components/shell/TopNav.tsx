import { Link } from '@tanstack/react-router';
import { ThemeToggle } from './ThemeToggle';

/**
 * 顶栏：品牌字标 + 分组导航 + 右侧操作。
 *
 * 分组与插件后台一级菜单一致（首页装修 / 内容 / 交易 / 用户 / 系统），
 * 用原生 <details> 做下拉：键盘可达、无需 JS 状态。
 */
type NavGroup = { label: string; items: { to: string; label: string }[] };

const GROUPS: NavGroup[] = [
  {
    label: '首页装修',
    items: [
      { to: '/home', label: '编排' },
      { to: '/content', label: '片库' },
      { to: '/categories', label: '分类' },
    ],
  },
  {
    label: '内容',
    items: [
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
      { to: '/settings', label: '设置' },
    ],
  },
];

export function TopNav() {
  return (
    <header className="flex h-(--sf-topbar-height) shrink-0 items-center gap-4">
      <div className="flex items-baseline gap-2">
        <b className="text-lg font-bold tracking-tight">Starveil</b>
        <span className="font-mono text-xs font-bold tracking-[0.22em] text-fg3">OPS</span>
      </div>

      <nav className="ml-2 flex items-center gap-4" aria-label="主导航">
        <Link to="/" activeOptions={{ exact: true }} className="text-sm font-semibold text-fg3 hover:text-fg2">
          概览
        </Link>

        {GROUPS.map((group) => (
          <details key={group.label} className="group relative">
            <summary className="cursor-pointer list-none text-sm font-semibold text-fg3 hover:text-fg2 group-open:text-fg">
              {group.label}
            </summary>
            <div className="absolute left-0 top-7 z-20 min-w-40 rounded-control bg-tile p-1 shadow-lg">
              {group.items.map((item) => (
                <Link
                  key={item.to}
                  to={item.to}
                  className="block truncate rounded-chip px-2 py-1.5 text-sm text-fg2 hover:bg-tile2 hover:text-fg"
                >
                  {item.label}
                </Link>
              ))}
            </div>
          </details>
        ))}
      </nav>

      <div className="flex-1" />

      <ThemeToggle />
      <Link to="/collect" className="h-7 rounded-full bg-lime px-3 text-sm font-bold leading-7 text-ink">
        采集
      </Link>
    </header>
  );
}
