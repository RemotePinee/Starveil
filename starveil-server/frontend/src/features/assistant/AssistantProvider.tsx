import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';

/**
 * AI 助手面板的全局开关状态。
 *
 * 挂 App 级：FAB 触发、`/assistant` 深链兜底都调它，
 * 避免两套并行的 UI 与各自为政的 state。
 *
 * 注意：本组件**不能**用任何 Router hook（useNavigate/useRouterState）——
 * 它挂在 `RouterProvider` 外面，拿不到 Router context，首屏会直接抛错白屏。
 * 深链兜底的重定向放在路由层（`routes/web/assistant.tsx`），
 * 打开面板的信号通过 `AssistantRouteBridge`（Router 内部）转进来。
 */
type AssistantContextValue = {
  open: boolean;
  openAssistant: () => void;
  closeAssistant: () => void;
};

const AssistantContext = createContext<AssistantContextValue | null>(null);

export function AssistantProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const openAssistant = useCallback(() => setOpen(true), []);
  const closeAssistant = useCallback(() => setOpen(false), []);
  const value = useMemo(
    () => ({ open, openAssistant, closeAssistant }),
    [open, openAssistant, closeAssistant],
  );
  return <AssistantContext.Provider value={value}>{children}</AssistantContext.Provider>;
}

export function useAssistant(): AssistantContextValue {
  const ctx = useContext(AssistantContext);
  if (!ctx) throw new Error('useAssistant 必须在 AssistantProvider 内使用');
  return ctx;
}
