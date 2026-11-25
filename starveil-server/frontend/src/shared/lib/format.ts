/** 播放量：中文站点的口径，超过一万用「万」，保留一位小数。 */
export function compactCount(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '';
  if (value >= 100_000_000) return `${(value / 100_000_000).toFixed(1)}亿`;
  if (value >= 10_000) return `${(value / 10_000).toFixed(1)}万`;
  return String(value);
}

/** 详情链接由 Go 渲染；SPA 不注册 /vod/*，避免与 SSR 抢路由。 */
export function vodHref(vodId: number): string {
  return `/detail/${vodId}`;
}

/** 卡片副信息：年份、地区、备注，空值不留下多余分隔符。 */
export function vodMeta(vod: { vod_year: string; vod_area: string; vod_remarks: string }): string {
  return [vod.vod_year, vod.vod_area, vod.vod_remarks].filter(Boolean).join(' · ');
}

const URL_BASE = 'https://starveil.invalid';
const MAX_INTERNAL_PATH = 300;
const MAX_EXTERNAL_URL = 2000;

/** 控制字符和反斜杠会被浏览器规范化成另一个 origin（`/\evil` → `//evil`）。 */
function hasUnsafeURLChars(value: string): boolean {
  if (value.includes('\\')) return true;
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

/**
 * 只接受本站绝对路径。
 *
 * 登录回跳、消息跳转这类"服务端/查询串给的目标"必须走这里：
 * `//evil.example`、`/\evil.example`、`javascript:` 都返回空串。
 */
export function safeInternalPath(raw: string): string {
  const value = raw.trim();
  if (!value || value.length > MAX_INTERNAL_PATH) return '';
  if (!value.startsWith('/') || value.startsWith('//') || hasUnsafeURLChars(value)) return '';
  try {
    const parsed = new URL(value, URL_BASE);
    if (parsed.origin !== URL_BASE) return '';
    const path = `${parsed.pathname}${parsed.search}${parsed.hash}`;
    return path.startsWith('/') && !path.startsWith('//') ? path : '';
  } catch {
    return '';
  }
}

/**
 * 外链/收藏入口的目标：站内路径原样返回；http(s) 外链保留原值；其余协议丢弃。
 *
 * React 的 `href` 不会自动过滤 `javascript:`，后台/采集数据一旦被污染，
 * 点击就是同源 XSS。这里只放行能安全交给浏览器导航的协议。
 */
export function safeExternalHref(raw: string): string {
  const value = raw.trim();
  if (!value || value.length > MAX_EXTERNAL_URL || hasUnsafeURLChars(value)) return '';

  const internal = safeInternalPath(value);
  if (internal) return internal;

  // 协议相对地址仍是外链；显式补成 https，避免在 http 页面下退化。
  const candidate = value.startsWith('//') ? `https:${value}` : value;
  if (!/^https?:\/\//i.test(candidate)) return '';
  try {
    const parsed = new URL(candidate);
    if ((parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || parsed.username || parsed.password) {
      return '';
    }
    // 绝对地址保留用户填写形态（现有后台/配置读取的是同一个串）；
    // 协议相对地址补成 https 后再交给浏览器。
    return value.startsWith('//') ? parsed.href : value;
  } catch {
    return '';
  }
}

/**
 * iframe 的第三方解析地址。
 *
 * 解析站必须在 https 下：生产页面本身是 https，混合内容会被浏览器拦；
 * 同时拒绝 javascript:/data: 等同源脚本入口。站内相对路径仍允许（由 CSP 自身约束）。
 */
export function safeFrameUrl(raw: string): string {
  const value = raw.trim();
  if (!value || value.length > 4000 || hasUnsafeURLChars(value)) return '';
  try {
    const parsed = new URL(value, URL_BASE);
    if (parsed.protocol !== 'https:' || parsed.username || parsed.password) return '';
    if (parsed.origin === URL_BASE) return safeInternalPath(value);
    return parsed.href;
  } catch {
    return '';
  }
}

/** 首页快捷入口的目标：优先站内影片，其次安全外链。 */
export function linkHref(link: { target_type: string; target_id: number; url: string }): string {
  if (link.target_type === 'vod' && link.target_id > 0) return vodHref(link.target_id);
  return safeExternalHref(link.url) || '#';
}

const HERO_DESC_MAX_UNITS = 64;

function displayUnit(code: number): number {
  return code <= 0xff ? 0.52 : 1;
}

/**
 * 轮播副标题两行截断（528px 宽下第一行约 40 字，第二行约六成位置即加省略号，避免铺满两行）。
 */
export function clampHeroDesc(raw: string, maxUnits = HERO_DESC_MAX_UNITS): string {
  const text = raw.trim().replace(/\s+/g, ' ');
  if (!text) return '';
  let total = 0;
  for (const ch of text) total += displayUnit(ch.codePointAt(0) ?? 0);
  if (total <= maxUnits) return text;

  const budget = Math.max(4, maxUnits - 1);
  let used = 0;
  let out = '';
  for (const ch of text) {
    const w = displayUnit(ch.codePointAt(0) ?? 0);
    if (used + w > budget) break;
    used += w;
    out += ch;
  }
  return `${out.replace(/[，。、；：,\s]+$/u, '')}…`;
}
