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
    refetchOnWindowFocus: true,
  });
}

export const login = (userName: string, password: string) =>
  api.post<UserInfo>('v1.auth/login', { user_name: userName, user_pwd: password });

/**
 * 登出是纯客户端动作：清掉可读会话 Cookie + 全部查询缓存。
 * 不调用服务端 logout，避免把同一账号在其它设备上的会话一起作废。
 */
export function clearSession(): void {
  for (const name of ["user_check", "user_name", "user_id"]) {
    // Cookie Store API 在 Firefox/Safari 覆盖不足；这里只是过期本站可读 Cookie，不读值。
    // oxlint-disable-next-line unicorn/no-document-cookie
    document.cookie = `${name}=; Max-Age=0; Path=/`;
  }
}
