import { safeExternalHref } from '@/shared/lib/format';

/**
 * 规范化 App 下载地址，确保供二维码编码与点击下载使用的目标安全且完整。
 *
 * 后台允许填完整 http(s) 外链或站内 `/...` 路径；若填站内相对路径，
 * 必须拼成带协议与域名的完整地址，手机相机扫码才打得开。
 * 任何不安全协议（如 `javascript:`）或无效值一律返回空串。
 */
export function resolveAppDownloadUrl(raw: string, origin = ''): string {
  const safe = safeExternalHref(raw);
  if (!safe) return '';
  if (!safe.startsWith('/')) return safe;

  const base = origin.trim();
  if (!/^https?:\/\//i.test(base)) return '';
  try {
    const parsed = new URL(base);
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return '';
    return new URL(safe, parsed.origin).href;
  } catch {
    return '';
  }
}
