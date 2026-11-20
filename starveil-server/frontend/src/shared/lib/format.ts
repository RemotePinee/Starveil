/** 播放量：中文站点的口径，超过一万用「万」，保留一位小数。 */
export function compactCount(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '';
  if (value >= 100_000_000) return `${(value / 100_000_000).toFixed(1)}亿`;
  if (value >= 10_000) return `${(value / 10_000).toFixed(1)}万`;
  return String(value);
}

/** 详情链接由 Go 渲染；SPA 不注册 /vod/*，避免与 SSR 抢路由。 */
export function vodHref(vodId: number): string {
  return `/vod/${vodId}`;
}

/** 卡片副信息：年份、地区、备注，空值不留下多余分隔符。 */
export function vodMeta(vod: { vod_year: string; vod_area: string; vod_remarks: string }): string {
  return [vod.vod_year, vod.vod_area, vod.vod_remarks].filter(Boolean).join(' · ');
}

/** 首页快捷入口的目标：优先站内影片，其次外链。 */
export function linkHref(link: { target_type: string; target_id: number; url: string }): string {
  if (link.target_type === 'vod' && link.target_id > 0) return vodHref(link.target_id);
  return link.url || '#';
}
