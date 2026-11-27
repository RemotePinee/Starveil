import type { Startup } from '@/shared/api/types';

/**
 * 后台配置的「短剧分类」集合。
 *
 * 三个来源合并（与后台「基础 → 短剧」的配置一一对应）：
 *   - shortplay_type_id    单个主分类（老配置）
 *   - shortplay_types      顶部 Tab 用的分类
 *   - shortplay_categories 两级分类树（含子分类）
 *
 * 为什么要有这个函数：判断"这部片是不是短剧"原来散在短剧详情页里，
 * 播放页完全不知道这件事，于是短剧点进去被当成普通片交给播放器，
 * 红果那种需要 CENC 解密的流在浏览器里只会一直转圈、连提示都没有。
 * 现在判定只有这一处，谁需要谁调用。
 */
export function shortplayTypeIds(startup?: Startup): Set<number> {
  const ids = new Set<number>();
  if (!startup) return ids;
  if (startup.shortplay_type_id > 0) ids.add(startup.shortplay_type_id);
  for (const item of startup.shortplay_types ?? []) {
    if (item.type_id > 0) ids.add(item.type_id);
  }
  for (const parent of startup.shortplay_categories ?? []) {
    if (parent.id > 0) ids.add(parent.id);
    for (const child of parent.children ?? []) {
      if (child.id > 0) ids.add(child.id);
    }
  }
  return ids;
}

/**
 * 该分类是否属于短剧。
 *
 * 注意是「按后台配置的分类」判定，不是按线路或片源域名：
 * 短剧里河马源在网页端其实能播，但产品要求短剧统一引导到 App，
 * 所以只要分类命中就一律提示，不看它具体来自哪个源。
 */
export function isShortPlayCategory(typeId: number | undefined, startup?: Startup): boolean {
  if (!typeId || typeId <= 0) return false;
  return shortplayTypeIds(startup).has(typeId);
}
