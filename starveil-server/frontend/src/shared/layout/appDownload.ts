import { safeExternalHref } from '@/shared/lib/format';

/**
 * 规范化 App 下载地址，确保供二维码编码与点击下载使用的目标安全且完整。
 *
 * 后台允许填：
 * - 完整 http(s) 外链（APK / IPA / App Store / TestFlight / 落地页）；
 * - 站内 `/...` 路径（补全协议与域名，保证手机相机扫码可打开）；
 * - 合法 iOS OTA 安装链接（`itms-services://?action=download-manifest&url=https://...`）。
 * 任何不安全协议（如 `javascript:`）或无效值一律返回空串。
 */
export function resolveAppDownloadUrl(raw: string, origin = ''): string {
  const trimmed = raw.trim();
  if (!trimmed) return '';
  if (isValidIosOtaUrl(trimmed)) return trimmed;

  const safe = safeExternalHref(trimmed);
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

function isValidIosOtaUrl(raw: string): boolean {
  if (!raw.toLowerCase().startsWith('itms-services://')) return false;
  try {
    const u = new URL(raw);
    if (u.searchParams.get('action') !== 'download-manifest') return false;
    const manifest = u.searchParams.get('url')?.trim() ?? '';
    const parsedManifest = new URL(manifest);
    return parsedManifest.protocol === 'https:' && parsedManifest.hostname.length > 0;
  } catch {
    return false;
  }
}
