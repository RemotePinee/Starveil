export type LoginSearch = { redirect?: string };

/** 只允许站内绝对路径；`//evil.com` 与协议地址一律丢弃，避免开放重定向。 */
export function validateLoginSearch(raw: Record<string, unknown>): LoginSearch {
  const redirect = typeof raw.redirect === 'string' ? raw.redirect : '';
  const safe = redirect.startsWith('/') && !redirect.startsWith('//') && redirect.length <= 300;
  return safe ? { redirect } : {};
}
