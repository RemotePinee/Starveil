export const HOME_MODULES = [
  'banner',
  'trailer',
  'featured',
  'links',
  'blocks',
  'continue',
  'topic',
  'live',
  'hot',
  'guess',
] as const;
export type HomeModule = (typeof HOME_MODULES)[number];

const KNOWN = new Set<string>(HOME_MODULES);

/**
 * 后台 `home_modules` 是渲染顺序：认识的值按原顺序保留，未知值丢弃，
 * 缺省时用全量默认顺序。Web 与 App 共用同一份配置语义。
 */
export function moduleOrder(raw: readonly string[] | undefined): HomeModule[] {
  const seen = new Set<HomeModule>();
  const out: HomeModule[] = [];
  for (const value of raw ?? []) {
    if (!KNOWN.has(value)) continue;
    const module = value as HomeModule;
    if (seen.has(module)) continue;
    seen.add(module);
    out.push(module);
  }
  return out.length > 0 ? out : [...HOME_MODULES];
}
