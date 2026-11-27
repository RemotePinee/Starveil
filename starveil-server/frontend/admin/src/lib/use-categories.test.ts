import { QueryClient } from '@tanstack/react-query';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  CATEGORIES_LITE_QUERY_KEY,
  CATEGORIES_QUERY_KEY,
  fetchCategoriesLite,
  invalidateCategoriesCache,
} from './use-categories';
import { api } from './api';

describe('use-categories 共享缓存', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('同屏多次并发读取轻量分类时只发一次 categories?with_count=0 请求', async () => {
    const getSpy = vi.spyOn(api, 'get').mockResolvedValue({
      list: [
        { id: 1, name: '电影', parent_id: 0 },
        { id: 6, name: '动作片', parent_id: 1 },
      ],
    });
    const qc = new QueryClient({
      defaultOptions: { queries: { staleTime: 60_000 } },
    });

    // 模拟片库表格 20 行同时挂载触发的并发 fetchQuery：必须合并为 1 次 HTTP 请求。
    const results = await Promise.all(
      Array.from({ length: 20 }, () =>
        qc.fetchQuery({
          queryKey: CATEGORIES_LITE_QUERY_KEY,
          queryFn: fetchCategoriesLite,
          staleTime: 60_000,
        }),
      ),
    );

    expect(getSpy).toHaveBeenCalledTimes(1);
    expect(getSpy).toHaveBeenCalledWith('categories?with_count=0');
    expect(results).toHaveLength(20);
    expect(results[0]).toEqual([
      { id: 1, name: '电影', parent_id: 0 },
      { id: 6, name: '动作片', parent_id: 1 },
    ]);
  });

  it('invalidateCategoriesCache 同时作废管理表与全站轻量下拉缓存', async () => {
    const qc = new QueryClient();
    const inv = vi.spyOn(qc, 'invalidateQueries');

    await invalidateCategoriesCache(qc);

    expect(inv).toHaveBeenCalledWith({ queryKey: CATEGORIES_QUERY_KEY });
    expect(inv).toHaveBeenCalledWith({ queryKey: CATEGORIES_LITE_QUERY_KEY });
    expect(inv).toHaveBeenCalledWith({ queryKey: ['resource', 'categories'] });
  });
});
