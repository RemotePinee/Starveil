import { lazy, Suspense, useEffect } from 'react';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import { useAssistant } from './AssistantProvider';
import { AssistantFab } from './AssistantFab';

/**
 * 助手宿主：FAB + 面板 + `/assistant` 深链桥接。
 *
 * 必须挂在 Router 内部（rootRoute 的 component 里）：
 * - `AssistantFab` 用 `useRouterState` 判断是否播放页；
 * - 深链桥接要 `useNavigate` 清掉 `?assistant=1`。
 * 挂在 `RouterProvider` 外面会拿不到 Router context，首屏抛
 * "Cannot read properties of null (reading 'stores')" 直接白屏。
 *
 * 面板按需加载：FAB 极薄进主包，点击才拉 chunk。
 */
const AssistantPanel = lazy(() =>
  import('./AssistantPanel').then((m) => ({ default: m.AssistantPanel })),
);

export function AssistantHost() {
  const { open, closing, openAssistant, closeAssistant } = useAssistant();
  const navigate = useNavigate();
  const wantAssistant = useRouterState({
    select: (s) => (s.location.search as { assistant?: number } | undefined)?.assistant,
  });

  // /assistant 深链：路由 beforeLoad 重定向到 /?assistant=1，这里开面板并清参数
  useEffect(() => {
    if (wantAssistant !== 1) return;
    openAssistant();
    void navigate({ to: '/', search: {}, replace: true });
  }, [wantAssistant, openAssistant, navigate]);

  return (
    <>
      <AssistantFab />
      {open ? (
        <Suspense fallback={null}>
          <AssistantPanel open={open} closing={closing} onClose={closeAssistant} />
        </Suspense>
      ) : null}
    </>
  );
}
