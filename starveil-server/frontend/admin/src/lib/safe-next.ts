const URL_BASE = 'https://admin.starveil.invalid';

/**
 * 登录后的后台回跳地址。
 *
 * 只接受本站绝对路径；`//evil.example`、`/\evil.example`、控制字符与外部 URL
 * 都退回 `/`，避免登录成功后被当成开放重定向跳板。
 */
function hasUnsafeChars(value: string): boolean {
  if (value.includes('\\')) return true;
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

export function safeNextPath(raw: string): string {
  const value = raw.trim();
  if (!value || value.length > 300) return '/';
  if (!value.startsWith('/') || value.startsWith('//')) return '/';
  if (hasUnsafeChars(value)) return '/';
  try {
    const parsed = new URL(value, URL_BASE);
    if (parsed.origin !== URL_BASE) return '/';
    const path = `${parsed.pathname}${parsed.search}${parsed.hash}`;
    return path.startsWith('/') && !path.startsWith('//') ? path : '/';
  } catch {
    return '/';
  }
}
