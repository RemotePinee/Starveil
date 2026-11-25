/**
 * 首页预告板块纯计算逻辑：索引循环、透明图宽高比判别、文案清洗与评分格式化。
 *
 * 抽成纯函数模块供 `TrailerMattingStage` / `TrailerOpaqueStage` 共用，并由 Vitest 单测覆盖。
 */

/** 宽幅透明主视觉阈值（参考站底图比例约 1750/650 ≈ 2.69；>=1.85 视作宽幅舞台透明底图）。 */
export const WIDE_CUTOUT_MIN_RATIO = 1.85;

/** 环形索引归一化，兼容负偏移与越界偏移。 */
export function wrapIndex(index: number, length: number): number {
  if (length <= 0) return 0;
  return ((index % length) + length) % length;
}

/** 判断透明主视觉是否按参考站全幅底图铺开（false 表示单体人物抠图，居中锚在右侧）。 */
export function isWideCutout(width: number, height: number): boolean {
  if (width <= 0 || height <= 0) return false;
  return width / height >= WIDE_CUTOUT_MIN_RATIO;
}

/** 过滤无意义的采集占位简介。 */
export function cleanBlurb(raw?: string): string {
  const s = raw?.trim() ?? '';
  return s && s !== '暂无' && s !== '暂无简介' ? s : '';
}

/** 格式化有效评分（<=0 或非法值返回空串）。 */
export function formatScore(raw?: string): string {
  const n = Number(raw);
  return Number.isFinite(n) && n > 0 ? n.toFixed(1) : '';
}

export type StripScrollMetrics = {
  scrollLeft: number;
  scrollWidth: number;
  clientWidth: number;
  containerLeft: number;
  itemLeft: number;
  itemWidth: number;
};

/**
 * 计算让缩略条内目标项横向居中的目标 scrollLeft（不溢出或无需滚动时返回 null）。
 */
export function centeredStripScrollLeft(m: StripScrollMetrics): number | null {
  const maxLeft = m.scrollWidth - m.clientWidth;
  if (maxLeft <= 1) return null;
  const delta = m.itemLeft - m.containerLeft - (m.clientWidth - m.itemWidth) / 2;
  return Math.max(0, Math.min(maxLeft, m.scrollLeft + delta));
}

/**
 * 仅在缩略条容器自身范围内横向居中滚动，禁止调用 scrollIntoView 以免把外层页面拉下来。
 */
export function scrollStripToCenter(container: HTMLElement | null, index: number): void {
  if (!container || container.scrollWidth <= container.clientWidth + 1) return;
  const item = container.children.item(index) as HTMLElement | null;
  if (!item) return;
  const cRect = container.getBoundingClientRect();
  const iRect = item.getBoundingClientRect();
  const left = centeredStripScrollLeft({
    scrollLeft: container.scrollLeft,
    scrollWidth: container.scrollWidth,
    clientWidth: container.clientWidth,
    containerLeft: cRect.left,
    itemLeft: iRect.left,
    itemWidth: iRect.width,
  });
  if (left !== null) container.scrollTo({ left, behavior: 'smooth' });
}
