import { describe, expect, it } from 'vitest';
import { resolveAppDownloadUrl } from './appDownload';

describe('resolveAppDownloadUrl', () => {
  it('空值与空白返回空串', () => {
    expect(resolveAppDownloadUrl('')).toBe('');
    expect(resolveAppDownloadUrl('   ')).toBe('');
  });

  it('保留合法的 http 与 https 下载链接并去掉首尾空格', () => {
    expect(resolveAppDownloadUrl('  https://dl.example.com/starveil.apk  ')).toBe(
      'https://dl.example.com/starveil.apk',
    );
    expect(resolveAppDownloadUrl('http://192.168.1.188:8080/uploads/app.apk')).toBe(
      'http://192.168.1.188:8080/uploads/app.apk',
    );
    expect(resolveAppDownloadUrl('//cdn.example.com/starveil.apk')).toBe('https://cdn.example.com/starveil.apk');
  });

  it('站内相对路径在提供站点 origin 时补全为完整可扫码地址', () => {
    expect(resolveAppDownloadUrl('/uploads/starveil.apk', 'https://starveil.example.com/home')).toBe(
      'https://starveil.example.com/uploads/starveil.apk',
    );
    expect(resolveAppDownloadUrl('/uploads/starveil.apk', '')).toBe('');
  });

  it('支持合法的 iOS OTA 安装协议并拒绝非 https manifest', () => {
    const validOta = 'itms-services://?action=download-manifest&url=https://api.example.com/api/v1.main/iosManifest.plist';
    expect(resolveAppDownloadUrl(validOta)).toBe(validOta);
    expect(resolveAppDownloadUrl('itms-services://?action=download-manifest&url=http://evil.com/a.plist')).toBe('');
    expect(resolveAppDownloadUrl('itms-services://?action=bad&url=https://api.example.com/a.plist')).toBe('');
  });

  it('拒绝 javascript 等不安全或非 http 协议', () => {
    expect(resolveAppDownloadUrl('javascript:alert(1)')).toBe('');
    expect(resolveAppDownloadUrl('data:text/html,hi')).toBe('');
    expect(resolveAppDownloadUrl('ftp://dl.example.com/app.apk')).toBe('');
    expect(resolveAppDownloadUrl('https://user:pass@dl.example.com/app.apk')).toBe('');
  });
});
