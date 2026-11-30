import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useNavigate, useRouterState } from '@tanstack/react-router';

/**
 * AI 助手面板的全局开关状态。
 *
 * 挂 App 级：FAB 触发、`/assistant` 深链兜底都调它，
 * 避免两套并行的 UI 与各自为政的 state。
 *
 * 不用 URL search 承载：列表页/详情页的 URL 不该被助手状态污染。
 */
type AssistantContextValue = {
  open: boolean;
  openAssistant: () => void;
  closeAssistant: () => void;
};

const AssistantContext = createContext<AssistantContextValue | null>(null);

export function AssistantProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();
  // /assistant 深链重定向到 /?assistant=1，读到标记就开面板并清掉
  const wantOpen = useRouterState({
    select: (s) => (s.location.search as { assistant?: number } | undefined)?.assistant,
  });
  useEffect(() => {
    if (wantOpen !== 1) return;
    setOpen(true);
    void navigate({ to: '/', search: {}, replace: true });
  }, [wantOpen, navigate]);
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
