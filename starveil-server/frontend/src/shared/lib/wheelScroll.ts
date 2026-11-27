/**
 * 把浏览器不同滚轮模式（像素 / 行 / 翻页）统一折算成垂直像素位移。
 */
export function normalizeWheelY(deltaY: number, deltaMode: number, pageHeight: number): number {
  if (!Number.isFinite(deltaY) || deltaY === 0) return 0;
  if (deltaMode === 1) return deltaY * 36;
  if (deltaMode === 2) return deltaY * Math.max(pageHeight * 0.85, 320);
  return deltaY;
}

export type ScrollMetrics = {
  scrollHeight: number;
  clientHeight: number;
  scrollTop: number;
};

/**
 * 判断某个内部可滚动元素在当前滚轮方向上是否还能继续滚动；
 * 若能滚动，全局阻尼滚轮让位给该容器（如选集区、移动抽屉、文本框）。
 */
export function canConsumeWheelY(el: ScrollMetrics, overflowY: string, deltaY: number): boolean {
  if (!/(auto|scroll|overlay)/.test(overflowY)) return false;
  if (el.scrollHeight <= el.clientHeight + 1) return false;
  if (deltaY < 0) return el.scrollTop > 0.5;
  if (deltaY > 0) return el.scrollTop + el.clientHeight < el.scrollHeight - 0.5;
  return false;
}
