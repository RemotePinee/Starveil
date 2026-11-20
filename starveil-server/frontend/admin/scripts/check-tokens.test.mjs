import { describe, expect, it } from 'vitest';
import { scanText } from './check-tokens.mjs';

/** names 取命中的规则名，方便断言"该拦的拦了、该放的放了"。 */
function names(text) {
  return scanText(text).map((v) => v.name);
}

describe('令牌闸门规则', () => {
  it('拦十六进制颜色与色彩函数', () => {
    expect(names("const c = '#63a451';")).toContain('十六进制颜色');
    expect(names('background: rgba(0, 0, 0, 0.5);')).toContain('色彩函数');
  });

  it('拦 Tailwind 内置调色板，放行 @theme 里的令牌色', () => {
    expect(names('<b className="text-white bg-black/70" />')).toContain('Tailwind 内置调色板');
    expect(names('<b className="text-red-500" />')).toContain('Tailwind 内置调色板');
    expect(names('<b className="text-lime bg-tile2 text-fg3/50 bg-onimage" />')).toEqual([]);
  });

  it('拦内联 style 里的颜色与像素', () => {
    expect(names("<div style={{ color: '#123456' }} />")).toContain('内联 style 颜色');
    expect(names("<div style={{ width: '40px' }} />")).toContain('内联 style 像素');
    expect(names('<div style={{ background: "var(--sf-poster-1)" }} />')).toEqual([]);
  });
});
