/**
 * 全站后台共用的分类缓存查询。
 *
 * 之前片库页的 `<VodCategoryAction>` 把 `useEffect -> GET categories` 放进每一行，
 * 20 行表格一挂载就并发打出 20 个 `categories` 请求，直接把 nginx 限流与 MySQL 打爆。
 * 收口到 React Query 单一查询键后，同屏任意数量组件共享 1 次请求与 60s 内存缓存；
 * 下拉选择器默认走 `categories?with_count=0`，连服务端冷查询也不触碰 31 万行 vod 表。
 */
import { useQuery, type QueryClient } from '@tanstack/react-query';
import { api } from './api';

export type CategoryItem = {
  id: number;
  name: string;
  parent_id?: number;
  sort?: number;
  vod_count?: number;
};

export const CATEGORIES_QUERY_KEY = ['admin', 'categories'] as const;
export const CATEGORIES_LITE_QUERY_KEY = ['admin', 'categories', 'lite'] as const;

const CATEGORY_STALE_MS = 60_000;

/** 轻量分类取数函数：供 useCategoriesLite 与预热/测试复用同一请求口径。 */
export async function fetchCategoriesLite(): Promise<CategoryItem[]> {
  const res = await api.get<{ list: CategoryItem[] }>('categories?with_count=0');
  return res.list ?? [];
}

/** 拉取不含影片计数的全部分类，供换分类、轮播、采集绑定、补图等选择器毫秒级复用。 */
export function useCategoriesLite() {
  return useQuery({
    queryKey: CATEGORIES_LITE_QUERY_KEY,
    queryFn: fetchCategoriesLite,
    staleTime: CATEGORY_STALE_MS,
  });
}

/** 主动使分类管理与全站分类下拉缓存一起失效。 */
export async function invalidateCategoriesCache(queryClient: QueryClient): Promise<void> {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: CATEGORIES_QUERY_KEY }),
    queryClient.invalidateQueries({ queryKey: CATEGORIES_LITE_QUERY_KEY }),
    queryClient.invalidateQueries({ queryKey: ['resource', 'categories'] }),
  ]);
}
