import { useEffect } from 'react';
import { useNavigate, useRouterState } from '@tanstack/react-router';

/**
 * 未登录时统一跳到 /login，并带回跳地址。
 *
 * 为什么不在各页面里渲染登录框：那样每个页面都有一份登录逻辑，
 * 而且会先渲染页面骨架再切登录框，看起来像"反复横跳"。
 */
export function useAuthGuard(authed: boolean, reason?: string) {
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  useEffect(() => {
    if (authed) return;
    void navigate({
      to: '/login',
      search: { next: pathname, reason: reason ?? '会话已失效，请重新登录' },
    });
  }, [authed, navigate, pathname, reason]);
}
