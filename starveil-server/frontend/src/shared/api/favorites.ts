import { useMemo } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from './client';
import { useSession } from './auth';
import type { Favorite, Page } from './types';

export const favoriteKeys = {
  all: ['account', 'favorites'] as const,
  index: () => ['account', 'favorites', 'index'] as const,
};

const fetchFavoriteIndex = () =>
  api.get<Page<Favorite>>('v1.user/favs', { page: 1, limit: 200, ulog_type: 2 });

/**
 * 当前登录用户的收藏 ID 集合：供首页 Hero、详情页与播放页共享真实收藏态，
 * 避免刷新后心形图标永远回落为“未收藏”。
 */
export function useFavoriteIds() {
  const session = useSession();
  const query = useQuery({
    queryKey: favoriteKeys.index(),
    queryFn: fetchFavoriteIndex,
    enabled: Boolean(session.data),
    staleTime: 60 * 1000,
    retry: 1,
    meta: { silent: true },
  });

  const ids = useMemo(() => {
    const set = new Set<number>();
    for (const item of query.data?.list ?? []) {
      set.add(item.vod_id);
    }
    return set;
  }, [query.data?.list]);

  return { ids, isLoading: query.isLoading, isReady: query.isSuccess };
}

/** 收藏/取消收藏变更：带乐观更新、失败回滚与全站收藏缓存同步。 */
export function useFavoriteToggle() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async ({ vodId, nextFavorited }: { vodId: number; nextFavorited: boolean }) => {
      if (nextFavorited) {
        await api.post<null>('v1.user/ulog', { id: vodId });
      } else {
        await api.del<null>('v1.user/ulog', { ids: String(vodId), type: 2 });
      }
      return { vodId, nextFavorited };
    },
    onMutate: async ({ vodId, nextFavorited }) => {
      const key = favoriteKeys.index();
      await queryClient.cancelQueries({ queryKey: key });
      const prev = queryClient.getQueryData<Page<Favorite>>(key);
      queryClient.setQueryData<Page<Favorite>>(key, (old) => {
        const current = old?.list ?? [];
        const exists = current.some((item) => item.vod_id === vodId);
        let list = current;
        if (nextFavorited && !exists) {
          list = [{ vod_id: vodId, title: '', poster: '', created_at: Math.floor(Date.now() / 1000) }, ...current];
        } else if (!nextFavorited && exists) {
          list = current.filter((item) => item.vod_id !== vodId);
        }
        return {
          total: old ? Math.max(0, old.total + (nextFavorited ? (exists ? 0 : 1) : exists ? -1 : 0)) : list.length,
          page: old?.page ?? 1,
          limit: old?.limit ?? 200,
          list,
        };
      });
      return { prev, key };
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.prev !== undefined) {
        queryClient.setQueryData(ctx.key, ctx.prev);
      }
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: favoriteKeys.all });
    },
  });
}
