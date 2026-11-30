import { useEffect, type RefObject } from 'react';

/**
 * 浮层关闭的统一逻辑：点外部、按 Escape。
 *
 * 收敛自三处各写一遍的实现：
 * - `shared/layout/HeaderAppDownload.tsx`（hover 浮层）
 * - `features/withdraw/WithdrawPage.tsx`（mousedown 关）
 * - `features/watch/DanmuColorPicker.tsx`（mousedown 关）
 *
 * 只做关闭判定，不碰定位与焦点——那些归 Popover/Dialog 各自处理。
 *
 * 用法：
 * ```ts
 * useDismissable({ open, onDismiss, refs: [triggerRef, panelRef] });
 * ```
 *
 * refs 里的元素（触发器 + 面板）被点中时不算"外部"，
 * 否则点触发器会先关闭再被 onClick 打开，形成闪烁。
 */
export function useDismissable({
  open,
  onDismiss,
  refs,
  closeOnEscape = true,
}: {
  open: boolean;
  onDismiss: () => void;
  /** 视为"内部"的元素：触发器与面板都要放进来 */
  refs: Array<RefObject<HTMLElement | null>>;
  /** 某些场景（如 Dialog 有未保存内容）由业务层自己处理 Esc */
  closeOnEscape?: boolean;
}): void {
  useEffect(() => {
    if (!open) return;

    const isInside = (target: EventTarget | null): boolean => {
      if (!(target instanceof Node)) return false;
      return refs.some((ref) => ref.current?.contains(target) ?? false);
    };

    const onPointerDown = (event: PointerEvent) => {
      if (!isInside(event.target)) onDismiss();
    };

    const onKeyDown = (event: KeyboardEvent) => {
      if (closeOnEscape && event.key === 'Escape') {
        event.stopPropagation();
        onDismiss();
      }
    };

    // pointerdown 比 mousedown 更早，触摸/鼠标统一；capture 保证先于业务 onClick
    document.addEventListener('pointerdown', onPointerDown, true);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('pointerdown', onPointerDown, true);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open, onDismiss, refs, closeOnEscape]);
}
