import { useQuery } from '@tanstack/react-query';
import { api } from './client';
import type { UserInfo } from './types';

/** 会话只在内存/查询缓存里；令牌是 Cookie，不进 localStorage。 */
export const sessionKeys = {
  all: ['session'] as const,
  me: () => [...sessionKeys.all, 'me'] as const,
};

export const fetchMe = () => api.get<UserInfo>('v1.user/detail');

export function useSession() {
  return useQuery({
    queryKey: sessionKeys.me(),
    queryFn: fetchMe,
    staleTime: 60 * 1000,
    retry: false,
    refetchOnMount: false,
    refetchOnWindowFocus: true,
    meta: { silent: true },
  });
}

export const login = (userName: string, password: string) =>
  api.post<UserInfo>('v1.auth/login', { user_name: userName, user_pwd: password });

/**
 * 登出必须走服务端：会话 Cookie 已是 HttpOnly，浏览器脚本无法自行删除。
 *
 * 服务端会轮换会话盐并清 Cookie；代价是同一账号在其它设备上的旧 Cookie
 * 一起失效——这正是把被复制的会话真正吊销掉的方式。
 */
export const logout = () => api.post<null>('v1.auth/logout');
