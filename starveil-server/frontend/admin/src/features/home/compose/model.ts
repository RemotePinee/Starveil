/**
 * 首页编排的配置模型与纯函数。
 *
 * 组件只负责画，规则都在这里：解析 setting 里的 JSON、对齐插件的底栏约束、
 * 生成 PUT 的 items —— 这些逻辑改错会直接改坏线上首页，集中一处才好审。
 */
import { MODULE_LABELS } from '../preview-labels';
import { TAB_ICON_LABELS } from '../TabIcon';

export type Row = Record<string, unknown>;
export type Module = { key: string; on: boolean };
export type DockTab = { id: string; label: string; icon: string; mode: string; visible: boolean };

/** ComposeConfig 是编排页会改动的三项配置（对应 settings 的三个键）。 */
export type ComposeConfig = { modules: Module[]; dock: DockTab[]; icons: boolean };

export const ALL_MODULES = Object.keys(MODULE_LABELS);

/** 首屏冷加载占位模块顺序：让左栏「首页模块」第一帧就占满真实高度，避免 Dock 顶到上方再跳下来。 */
export const DEFAULT_MODULES: Module[] = ALL_MODULES.map((key) => ({ key, on: false }));

/**
 * 只对 Web 生效的模块。
 *
 * 「新片预告」客户端没有对应组件：`home_modules` 里的 trailer 会在 Android / iOS 的
 * 映射层被丢弃，不是「还没做」，是产品上不给 App 这个入口。
 */
export const WEB_ONLY_MODULES: ReadonlySet<string> = new Set(['trailer']);

/** 各端差异说明：挂在左栏模块名旁的信息图标 Tooltip 上，统一口径。 */
export const MODULE_HINTS: Record<string, string> = {
  trailer: '仅 Web 端生效；Android 与 iOS 端不含新片预告模块。',
  live: 'iOS 端暂未实现直播模块，目前仅 Android 与 Web 端生效。',
};

/** Dock 生效范围说明：挂在左栏 Dock 标题旁的信息图标 Tooltip 上。 */
export const DOCK_HINT = '当前仅 Android 端生效；iOS 使用原生液态玻璃底栏（固定首页 / 短剧 / 搜索），Web 端无底栏。';

/** 卡片形态：横卡吃横图，竖卡吃竖图。 */
export type CardShape = 'landscape' | 'portrait';

/**
 * 取卡片封面。
 *
 * 横卡优先横版海报（vod_pic_slide），没有横图时退回竖图：
 * object-fit cover 会裁中间，比空着强。竖卡只用竖图，横图塞进竖画框会切脸。
 *
 * 这个形态判断必须和两端真实卡片一致：Web 见 SpotlightRail / BlockRail，
 * App 见 HomeSections / HomeBlockSection。不一致的模块要出两个图位，
 * 见 FeaturedPage 的 position 分支。
 */
export function coverOf(
  vod: { vod_pic?: string; vod_pic_slide?: string },
  shape: CardShape,
): string {
  if (shape === 'landscape') return vod.vod_pic_slide || vod.vod_pic || '';
  return vod.vod_pic || '';
}

export const DEFAULT_DOCK: DockTab[] = [
  { id: 'home', label: '首页', icon: 'home', mode: 'home', visible: true },
  { id: 'second', label: '短剧', icon: 'shortplay', mode: 'shortplay', visible: true },
  { id: 'rank', label: '榜单', icon: 'rank', mode: 'rank', visible: true },
  { id: 'member', label: '会员', icon: 'vip', mode: 'vip', visible: true },
  { id: 'mine', label: '我的', icon: 'user', mode: 'user', visible: true },
];

export const ICONS = Object.keys(TAB_ICON_LABELS);

/** 客户端只认这 5 个栏位 id：增删都在这 5 个里取，最多 5 栏。 */
export const TAB_IDS = ['home', 'second', 'rank', 'member', 'mine'];

export const TAB_ID_LABELS: Record<string, string> = {
  home: '首页',
  second: '第二栏',
  rank: '榜单',
  member: '会员',
  mine: '我的',
};

export const MODES = ['home', 'topic', 'live', 'shortplay', 'rank', 'vip', 'user'];

export const MODE_LABELS: Record<string, string> = {
  home: '首页',
  topic: '专题列表',
  live: '直播',
  shortplay: '短剧',
  rank: '榜单',
  vip: '会员中心',
  user: '个人中心',
};

/** 解析 home_modules（JSON 数组），非法值回落空数组。 */
export function parseList(raw?: string): string[] {
  try {
    const v: unknown = JSON.parse(raw ?? '[]');
    return Array.isArray(v) ? v.map(String) : [];
  } catch {
    return [];
  }
}

/** 解析 bottom_tabs；缺字段按默认 5 栏补齐。 */
export function parseDock(raw?: string): DockTab[] {
  try {
    const v = JSON.parse(raw ?? '[]') as DockTab[];
    if (!Array.isArray(v) || v.length === 0) return DEFAULT_DOCK;
    return v
      .map((t) => ({
        id: String(t.id ?? ''),
        label: String(t.label ?? ''),
        icon: String(t.icon ?? 'topic'),
        mode: String(t.mode ?? 'topic'),
        visible: t.visible !== false,
      }))
      .slice(0, 5);
  } catch {
    return DEFAULT_DOCK;
  }
}

/**
 * applyDockRules 对齐插件 HomePage::tabsAction / syncMembershipTabs：
 * - 会员体系关闭时，会员行整行锁定并强制不显示，不占 5 个名额；
 * - 会员体系开着时，可见栏位最多 5 个，超了就把排在最后的非会员栏挤掉。
 *
 * 返回被挤掉的栏名，调用方据此提示——静默丢弃会让人以为保存没生效。
 */
export function applyDockRules(dock: DockTab[], memberOff: boolean): { dock: DockTab[]; dropped: string[] } {
  const locked = memberOff ? ['member'] : [];
  let next = dock.map((t) =>
    locked.includes(t.id) ? { ...t, visible: false, icon: 'vip', mode: 'vip' } : t,
  );
  const dropped: string[] = [];
  if (memberOff) return { dock: next, dropped };

  if (next.some((t) => t.id === 'member')) {
    next = next.map((t) => (t.id === 'member' ? { ...t, visible: true } : t));
  }
  let kept = 0;
  next = next.map((t) => {
    if (!t.visible) return t;
    kept += 1;
    if (kept <= 5) return t;
    dropped.push(t.label);
    return { ...t, visible: false };
  });
  return { dock: next, dropped };
}

/** buildItems 生成 PUT /settings 的 items；顺序即栏位 order。 */
export function buildItems(config: ComposeConfig, memberOff: boolean): Record<string, string> {
  const { dock } = applyDockRules(config.dock, memberOff);
  return {
    home_modules: JSON.stringify(config.modules.filter((m) => m.on).map((m) => m.key)),
    bottom_tabs: JSON.stringify(
      dock.map((t, i) => ({
        id: t.id,
        label: t.label,
        icon: t.icon,
        mode: t.mode,
        visible: t.visible,
        order: i,
      })),
    ),
    bottom_tab_icons: config.icons ? '1' : '0',
  };
}
