/**
 * 底栏图标：与客户端 `bottomTabIcon()` 的键一一对应。
 *
 * 白名单来自插件 `HomePage::TAB_ICONS`：home / topic / rank / vip / user /
 * shortplay / live。用同一套键，后台选什么客户端就画什么。
 */
export type TabIconKey = 'home' | 'topic' | 'rank' | 'vip' | 'user' | 'shortplay' | 'live';

export const TAB_ICON_LABELS: Record<TabIconKey, string> = {
  home: '首页',
  topic: '专题',
  rank: '榜单',
  vip: '会员',
  user: '我的',
  shortplay: '短剧',
  live: '直播',
};

const PATHS: Record<TabIconKey, string> = {
  home: 'M4 11l8-6 8 6M6.5 10.5V19h11v-8.5',
  topic: 'M5 5h14v14H5zM9 9h6M9 13h6',
  rank: 'M5 19V9M12 19V5M19 19v-7',
  vip: 'M4 17l3-9 5 5 5-5 3 9z',
  user: 'M12 11a3 3 0 100-6 3 3 0 000 6zM5.5 19.5c1.3-3 3.6-4.5 6.5-4.5s5.2 1.5 6.5 4.5',
  shortplay: 'M8 4h8a2 2 0 012 2v12a2 2 0 01-2 2H8a2 2 0 01-2-2V6a2 2 0 012-2zM11 9l4 3-4 3z',
  live: 'M3.5 7.5h17v11h-17zM8 4l4 2.5L16 4',
};

/** TabIcon 渲染一个 24×24 的线性图标，尺寸由 className 控制。 */
export function TabIcon({ icon, className }: { icon: string; className?: string }) {
  const key = (icon in PATHS ? icon : 'topic') as TabIconKey;
  return (
    <svg viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth="1.8">
      <path d={PATHS[key]} strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}
