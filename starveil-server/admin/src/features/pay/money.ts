/**
 * 金额换算：后端一律用「分」（int64）传值，界面一律展示「元」。
 *
 * 只允许在这里除以 100。服务端不做除法（浮点误差会让两端算出不同的数），
 * 页面各自 toFixed 也会漂出 1 分：退款页写 ¥29.90、对账页写 ¥29.89，
 * 运营第一反应就是"账对不上"，而实际只是格式化不统一。
 */

/** centsToYuan 分 → 元（两位小数）；缺失或非法返回 null，由调用方决定怎么展示。 */
export function centsToYuan(cents: number | null | undefined): string | null {
  if (cents === null || cents === undefined) return null;
  const n = Number(cents);
  if (!Number.isFinite(n)) return null;
  return (n / 100).toFixed(2);
}

/** yuanText 表格与提示里直接用的成品文案：没有金额给「—」，不拿 ¥0.00 冒充一笔零元。 */
export function yuanText(cents: number | null | undefined): string {
  const yuan = centsToYuan(cents);
  return yuan === null ? '—' : `¥${yuan}`;
}
