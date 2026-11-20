/**
 * fetchRows 的状态筛选：请求上真的带没带 status。
 *
 * 这层是「筛选控件 → 列表内容」的唯一接口，只测配置对象不够——
 * 空串是否被当成「全部」丢掉、显式档位是否压过 defaultFilter，
 * 只有看拼出来的 URL 才能确认。
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { RESOURCES, type ResourceConfig } from './schema';
import { fetchRows } from './resource-utils';

/** 把 fetch 换成一个只回空列表的桩，并把每次请求的 URL 记下来。 */
function stubFetch(): { urls: string[] } {
  const urls: string[] = [];
  vi.stubGlobal('fetch', async (url: string) => {
    urls.push(String(url));
    return new Response(JSON.stringify({ code: 200, msg: 'ok', data: { list: [], total: 0 } }), {
      headers: { 'Content-Type': 'application/json' },
    });
  });
  return { urls };
}

function cfgOf(key: string): ResourceConfig {
  const cfg = RESOURCES[key];
  if (!cfg) throw new Error(`缺少资源配置：${key}`);
  return cfg;
}

/** 取第一次请求里的查询参数。 */
function queryOf(urls: string[]): URLSearchParams {
  const first = urls[0];
  if (!first) throw new Error('没有发出请求');
  return new URL(first, 'http://localhost/').searchParams;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('fetchRows 的状态筛选', () => {
  it('页面没传档位时回落到 defaultFilter：进页面只看待审', async () => {
    const { urls } = stubFetch();
    await fetchRows(cfgOf('comments'), { page: 2, keyword: '' });
    const q = queryOf(urls);
    expect(q.get('status')).toBe('pending');
    expect(q.get('page')).toBe('2');
  });

  it('显式档位压过 defaultFilter（弹幕切到「正常」）', async () => {
    const { urls } = stubFetch();
    await fetchRows(cfgOf('danmaku'), { page: 1, keyword: '', filter: { status: '1' } });
    expect(queryOf(urls).get('status')).toBe('1');
  });

  it('「全部」把空串丢掉，不再回落到待审：已通过 / 误拒的历史行才出得来', async () => {
    const { urls } = stubFetch();
    await fetchRows(cfgOf('gbook'), { page: 1, keyword: '', filter: { status: '' } });
    expect(queryOf(urls).has('status')).toBe(false);
  });
});
