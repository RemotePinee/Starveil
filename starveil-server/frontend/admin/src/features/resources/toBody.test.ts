/**
 * 表单 → 请求体：开关字段的提交形态。
 *
 * 表单里的开关一律是布尔，后端字段却有 int（`vodplayer.need_parse`）与
 * bool（会员组的 `is_default` / `ad_free`）两种。提交成另一种就是
 * 400「请求体不是合法 JSON」——播放器页"关掉解析保存不了"就是这么来的。
 * 这里直接用真实的资源配置断言，顺带守住 schema 里的 `switchAs` 标注。
 */
import { describe, expect, it } from 'vitest';
import { RESOURCES, type ResourceConfig } from './schema';
import { toBody } from './resource-utils';

/** 取一个确实存在的资源配置；取不到直接失败，别让用例静默跳过。 */
function cfg(name: string): ResourceConfig {
  const found = RESOURCES[name];
  if (!found) throw new Error(`资源配置里没有 ${name}`);
  return found;
}

describe('toBody 的开关字段', () => {
  it('播放器 need_parse 提交成 1/0（Go 侧是 int）', () => {
    const off = toBody(cfg('players'), { code: 'hema', need_parse: false });
    const on = toBody(cfg('players'), { code: 'hema', need_parse: true });

    expect(off.need_parse).toBe(0);
    expect(on.need_parse).toBe(1);
  });

  it('会员组开关提交成布尔（Go 侧是 bool）', () => {
    const body = toBody(cfg('groups'), {
      name: '月卡',
      is_default: true,
      ad_free: false,
    });

    expect(body.is_default).toBe(true);
    expect(body.ad_free).toBe(false);
  });

  it('开关值是字符串时也能正确还原', () => {
    // 详情接口回来的是 "1"/"0"，回填表单后直接提交也不能变形
    expect(toBody(cfg('players'), { need_parse: '1' }).need_parse).toBe(1);
    expect(toBody(cfg('players'), { need_parse: '0' }).need_parse).toBe(0);
  });
});
