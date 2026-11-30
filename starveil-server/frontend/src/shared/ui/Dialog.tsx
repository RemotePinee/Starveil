import { useEffect, useId, useRef, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { X } from '@phosphor-icons/react';
import { cn } from '@/shared/lib/cn';

/**
 * 全局 Dialog：模态确认/表单弹层。
 *
 * 契约（Ui设计 + 架构）：
 * - portal；`role="dialog"`、`aria-modal="true"`，标题/描述正确关联；
 * - 打开时保存并转移焦点，Tab 循环，关闭后还原焦点；
 * - Escape 关闭；有未完成操作时才由业务层拦截（closeOnEscape=false）；
 * - 背景不可交互；打开时锁定页面滚动；
 * - 基座不写"确认/取消"文案，那属于调用方（ConfirmDialog 可做薄封装）。
 */

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

type DialogProps = {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  description?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  closeOnBackdrop?: boolean;
  /** 有未保存内容时设为 false，由业务层自己拦 Esc */
  closeOnEscape?: boolean;
  size?: 'sm' | 'md' | 'lg';
};

const SIZE: Record<NonNullable<DialogProps['size']>, string> = {
  sm: 'max-w-md',
  md: 'max-w-xl',
  lg: 'max-w-3xl',
};

export function Dialog({
  open,
  onClose,
  title,
  description,
  children,
  footer,
  closeOnBackdrop = true,
  closeOnEscape = true,
  size = 'md',
}: DialogProps) {
  const titleId = useId();
  const descId = useId();
  const panelRef = useRef<HTMLDivElement>(null);
  const restoreRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const previous = document.activeElement;
    restoreRef.current = previous instanceof HTMLElement ? previous : null;

    // 打开：焦点进面板，优先第一个可聚焦元素
    const panel = panelRef.current;
    const first = panel?.querySelector<HTMLElement>(FOCUSABLE);
    (first ?? panel)?.focus();

    // 锁定页面滚动，关闭时恢复原值
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && closeOnEscape) {
        event.preventDefault();
        onClose();
        return;
      }
      if (event.key !== 'Tab' || !panel) return;
      // focus trap：Tab 到头绕回开头，Shift+Tab 到开头绕回末尾
      const items = Array.from(panel.querySelectorAll<HTMLElement>(FOCUSABLE));
      if (items.length === 0) return;
      const firstItem = items[0]!;
      const lastItem = items[items.length - 1]!;
      if (event.shiftKey && document.activeElement === firstItem) {
        event.preventDefault();
        lastItem.focus();
      } else if (!event.shiftKey && document.activeElement === lastItem) {
        event.preventDefault();
        firstItem.focus();
      }
    };

    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('keydown', onKeyDown);
      document.body.style.overflow = prevOverflow;
      restoreRef.current?.focus();
    };
  }, [open, onClose, closeOnEscape]);

  if (!open) return null;

  return createPortal(
    <div className="fixed inset-0 z-[1100] flex items-center justify-center p-4">
      <div
        className="absolute inset-0 bg-scrim"
        aria-hidden
        onClick={closeOnBackdrop ? onClose : undefined}
      />
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descId : undefined}
        tabIndex={-1}
        className={cn(
          'relative flex max-h-[85vh] w-full flex-col overflow-hidden rounded-panel bg-elevated shadow-[var(--sf-shadow-soft)]',
          SIZE[size],
        )}
      >
        <div className="flex items-start gap-4 px-6 pt-5">
          <h2 id={titleId} className="min-w-0 flex-1 text-title font-semibold text-primary">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭"
            className="shrink-0 rounded-control p-1 text-tertiary transition-colors hover:bg-overlay hover:text-primary"
          >
            <X className="size-5" aria-hidden />
          </button>
        </div>
        {description ? (
          <p id={descId} className="px-6 pt-2 text-body leading-6 text-secondary">
            {description}
          </p>
        ) : null}
        <div className="min-h-0 flex-1 overflow-y-auto px-6 py-4">{children}</div>
        {footer ? <div className="border-t border-line px-6 py-4">{footer}</div> : null}
      </div>
    </div>,
    document.body,
  );
}
