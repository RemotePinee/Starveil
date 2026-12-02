import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';

/**
 * AI 助手面板的全局开关状态（含优雅退场动画状态 `closing`）。
 *
 * 挂 App 级：FAB 触发、`/assistant` 深链兜底与片卡跳转退场都调它。
 * 注意：本组件不能使用 Router hook（挂在 RouterProvider 外）。
 */
const PANEL_EXIT_MS = 180;

type AssistantContextValue = {
  open: boolean;
  closing: boolean;
  openAssistant: () => void;
  closeAssistant: () => void;
};

const AssistantContext = createContext<AssistantContextValue | null>(null);

export function AssistantProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const [closing, setClosing] = useState(false);
  const closeTimerRef = useRef<number | null>(null);

  const clearTimer = useCallback(() => {
    if (closeTimerRef.current !== null) {
      window.clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  }, []);

  useEffect(() => clearTimer, [clearTimer]);

  const openAssistant = useCallback(() => {
    clearTimer();
    setClosing(false);
    setOpen(true);
  }, [clearTimer]);

  const closeAssistant = useCallback(() => {
    if (!open || closing) return;
    clearTimer();
    setClosing(true);
    closeTimerRef.current = window.setTimeout(() => {
      closeTimerRef.current = null;
      setClosing(false);
      setOpen(false);
    }, PANEL_EXIT_MS);
  }, [open, closing, clearTimer]);

  const value = useMemo(
    () => ({ open, closing, openAssistant, closeAssistant }),
    [open, closing, openAssistant, closeAssistant],
  );
  return <AssistantContext.Provider value={value}>{children}</AssistantContext.Provider>;
}

export function useAssistant(): AssistantContextValue {
  const ctx = useContext(AssistantContext);
  if (!ctx) throw new Error('useAssistant 必须在 AssistantProvider 内使用');
  return ctx;
}

export function useOptionalAssistant(): AssistantContextValue | null {
  return useContext(AssistantContext);
}
