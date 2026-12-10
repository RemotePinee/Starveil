export type VersionPlatform = 'android' | 'ios';
export type IOSInstallMode = 'ipa_source' | 'cert_site' | 'ota';

export type VersionRow = {
  id: number;
  platform: VersionPlatform;
  install_mode: string;
  code: number;
  name: string;
  url: string;
  sha256: string;
  force: boolean;
  changelog: string;
  status: string;
  created_at: string;
};

export type VersionForm = {
  id: number;
  platform: VersionPlatform;
  install_mode: IOSInstallMode;
  code: string;
  name: string;
  url: string;
  sha256: string;
  force: boolean;
  changelog: string;
};

export const EMPTY_VERSION_FORM: VersionForm = {
  id: 0,
  platform: 'android',
  install_mode: 'ipa_source',
  code: '',
  name: '',
  url: '',
  sha256: '',
  force: false,
  changelog: '',
};

export type IOSModeSpec = {
  value: IOSInstallMode;
  label: string;
  shortLabel: string;
  hint: string;
  urlPlaceholder: string;
  urlHint: string;
};

const IOS_MODE_MAP: Record<IOSInstallMode, IOSModeSpec> = {
  ipa_source: {
    value: 'ipa_source',
    label: '开源软件源 / 未签名 IPA',
    shortLabel: '软件源 IPA',
    hint: '0 成本开源分发：填未签名 .ipa 直链，自动同步软件源 JSON（支持 SideStore / AltStore / 轻松签 / 巨魔）',
    urlPlaceholder: 'https://.../Starveil-1.1.0.ipa',
    urlHint: '填入公网 https 未签名 IPA 直链，支持点击右侧按钮自动解析 CFBundleVersion / 版本名 / SHA-256',
  },
  cert_site: {
    value: 'cert_site',
    label: '证书站分发页',
    shortLabel: '证书站页',
    hint: '对接逸雨签等 UDID 证书站「应用管理」分发页，iOS 端点击更新直达网页在线重签安装',
    urlPlaceholder: 'https://cer.iosk.cn/...',
    urlHint: '填入证书站应用分发页或下载落地页的 https 链接（无需 SHA-256）',
  },
  ota: {
    value: 'ota',
    label: '企业签 / 超级签 / Ad-Hoc OTA',
    shortLabel: 'OTA 直装',
    hint: '填已签名 .ipa 直链（后端自动生成 manifest.plist）或直接填 itms-services://，点击弹出系统原生安装框',
    urlPlaceholder: 'https://.../Starveil-signed.ipa 或 itms-services://?action=download-manifest&url=...',
    urlHint: '填入已签名 IPA 的 https 直链（自动生成 OTA plist）或现成的 itms-services:// 链接',
  },
};

export const IOS_MODE_OPTIONS: ReadonlyArray<IOSModeSpec> = [
  IOS_MODE_MAP.ipa_source,
  IOS_MODE_MAP.cert_site,
  IOS_MODE_MAP.ota,
];

export function getIOSModeSpec(mode: IOSInstallMode): IOSModeSpec {
  return IOS_MODE_MAP[mode];
}

export function normalizeIOSMode(raw?: string): IOSInstallMode {
  if (raw === 'cert_site' || raw === 'ota') return raw;
  return 'ipa_source';
}

export function installModeLabel(platform: string, mode?: string): string {
  if (platform !== 'ios') return 'APK 直链';
  const resolved = normalizeIOSMode(mode);
  return IOS_MODE_OPTIONS.find((item) => item.value === resolved)?.shortLabel ?? '软件源 IPA';
}

export function toVersionForm(row: VersionRow): VersionForm {
  const platform: VersionPlatform = row.platform === 'ios' ? 'ios' : 'android';
  return {
    id: row.id,
    platform,
    install_mode: platform === 'ios' ? normalizeIOSMode(row.install_mode) : 'ipa_source',
    code: String(row.code),
    name: row.name,
    url: row.url,
    sha256: row.sha256,
    force: Boolean(row.force),
    changelog: row.changelog,
  };
}

/** 更新说明按行存：一行一个改动点，客户端按行渲染，空行直接丢掉。 */
export function normalizeChangelog(text: string): string {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '')
    .join('\n');
}

export function isValidVersionURL(form: VersionForm): boolean {
  const trimmed = form.url.trim();
  if (/^https:\/\/.+/i.test(trimmed)) return true;
  if (form.platform === 'ios' && form.install_mode === 'ota') {
    return /^itms-services:\/\/\?.*action=download-manifest.*url=https%3A%2F%2F|^itms-services:\/\/\?.*action=download-manifest.*url=https:\/\//i.test(
      trimmed,
    );
  }
  return false;
}

export function isValidVersionSHA256(form: VersionForm): boolean {
  const trimmed = form.sha256.trim();
  if (form.platform === 'ios' && trimmed === '') return true;
  return /^[0-9a-f]{64}$/.test(trimmed);
}
