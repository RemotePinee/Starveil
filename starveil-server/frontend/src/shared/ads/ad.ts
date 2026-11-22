import type { AdSlot } from '@/shared/api/types';
import { safeExternalHref } from '@/shared/lib/format';

/**
 * 后台广告位的可见判定。
 *
 * 后端把 `status` 跟广告总开关绑定，但位 id（`description`）不是素材：
 * 只有图片、标题或副标题至少一项时才有东西可画，避免出现一个空白广告框。
 */
export function activeAd(slot: AdSlot | null | undefined): AdSlot | null {
  if (!slot || slot.status !== 1) return null;
  if (!slot.image && !slot.title && !slot.subtitle) return null;
  return slot;
}

/** 广告点击目标：只允许站内路径或 http(s)，其余一律不跳。 */
export function adHref(slot: AdSlot): string {
  return safeExternalHref(slot.url);
}

/** 后台允许 0 表示未配置；Web 给一个不锁死页面的最短展示时长。 */
export function adSeconds(slot: AdSlot, fallback = 3): number {
  return Math.max(1, Math.min(60, slot.seconds > 0 ? slot.seconds : fallback));
}

/** 信息流间隔：0/负数等于不插入；上限 20 防止后台误填造成一屏广告。 */
export function adInterval(slot: AdSlot): number {
  if (slot.interval <= 0) return 0;
  return Math.min(20, slot.interval);
}

/** 第 index 条内容后面是否要插一条信息流广告。 */
export function shouldInsertFeed(index: number, interval: number): boolean {
  return interval > 0 && (index + 1) % interval === 0;
}
