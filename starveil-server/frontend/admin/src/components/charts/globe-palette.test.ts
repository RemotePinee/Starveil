/**
 * 令牌 → cobe 颜色三元组。
 *
 * 这里钉住的是**生产构建**里的形态：vite 会把六位白色压成三位简写。
 * 三位简写的每个字符是半字节（f = 15），必须展开成两位再除以 255；
 * 直接 15/255≈0.06 会让球体从米白变成近黑——概览页"地球变黑"就是这么来的。
 *
 * 测试文件不受令牌闸门约束（见 scripts/check-tokens.mjs）：这里断言的是解析器，不是页面样式。
 */
import { describe, expect, it } from 'vitest';
import { parseRgb01 } from './GlobeRegions';

describe('parseRgb01', () => {
  it('三位简写按半字节展开，白色仍是白色', () => {
    expect(parseRgb01('#fff')).toEqual([1, 1, 1]);
    expect(parseRgb01('#000')).toEqual([0, 0, 0]);
    expect(parseRgb01('#a0c')).toEqual([0xaa / 255, 0, 0xcc / 255]);
  });

  it('六位写法保持原值', () => {
    expect(parseRgb01('#cbf22b')?.map((v) => Math.round(v * 255))).toEqual([0xcb, 0xf2, 0x2b]);
  });

  it('rgb 三元组可取，函数名里的字母不会混进分量', () => {
    expect(parseRgb01('rgb(255, 255, 255)')).toEqual([1, 1, 1]);
    expect(parseRgb01('rgba(10, 20, 30, 0.5)')).toEqual([10 / 255, 20 / 255, 30 / 255]);
  });

  it('无法识别的值返回 null（调用方回落兜底色）', () => {
    expect(parseRgb01('')).toBeNull();
    expect(parseRgb01('currentColor')).toBeNull();
  });
});
