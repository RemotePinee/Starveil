import { safeInternalPath } from '@/shared/lib/format';

export type LoginSearch = { redirect?: string };

/**
 * 只允许站内绝对路径。
 *
 * 不能只判 `startsWith('/')`：`//evil.com`、`/\evil.com`（浏览器会规范成
 * 协议相对地址）和带控制字符的路径都能绕过，登录成功后就变成开放重定向。
 * 统一用 URL 解析并比较 origin。
 */
export function validateLoginSearch(raw: Record<string, unknown>): LoginSearch {
  const redirect = typeof raw.redirect === 'string' ? safeInternalPath(raw.redirect) : '';
  return redirect ? { redirect } : {};
}
