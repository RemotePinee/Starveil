/**
 * 底栏图标：与客户端 `bottomTabIcon()` 的键一一对应。
 *
 * 白名单来自插件 `HomePage::TAB_ICONS`：home / topic / rank / vip / user /
 * shortplay / live。用同一套键，后台选什么客户端就画什么。
 *
 * 图形来自 Phosphor（与全站同一套图标库）；这里只是把"业务键 → 组件"的映射收在一处。
 */
import type { ComponentType } from 'react';
import {
  ChartBar,
  Crown,
  FilmStrip,
  FolderOpen,
  House,
  User,
  VideoCamera,
  type IconProps,
} from '@phosphor-icons/react';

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

const ICONS: Record<TabIconKey, ComponentType<IconProps>> = {
  home: House,
  topic: FolderOpen,
  rank: ChartBar,
  vip: Crown,
  user: User,
  shortplay: FilmStrip,
  live: VideoCamera,
};

/** TabIcon 渲染一个 24×24 的图标，尺寸由 className 控制；未知键退回专题。 */
export function TabIcon({ icon, className }: { icon: string; className?: string }) {
  const key = (icon in ICONS ? icon : 'topic') as TabIconKey;
  const Glyph = ICONS[key];
  return <Glyph className={className} aria-hidden />;
}
