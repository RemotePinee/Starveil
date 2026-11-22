import { describe, expect, it } from 'vitest';
import { safeNextPath } from './safe-next';

describe('safeNextPath', () => {
  it('keeps same-origin admin paths', () => {
    expect(safeNextPath('/admin/vod')).toBe('/admin/vod');
    expect(safeNextPath('/admin/orders?status=paid')).toBe('/admin/orders?status=paid');
  });

  it('rejects protocol-relative, backslash and external targets', () => {
    expect(safeNextPath('//evil.example')).toBe('/');
    expect(safeNextPath('/\\evil.example')).toBe('/');
    expect(safeNextPath('/\t/evil.example')).toBe('/');
    expect(safeNextPath('https://evil.example')).toBe('/');
    expect(safeNextPath('javascript:alert(1)')).toBe('/');
  });

  it('rejects empty and oversized input', () => {
    expect(safeNextPath('')).toBe('/');
    expect(safeNextPath(`/${'a'.repeat(400)}`)).toBe('/');
  });
});
