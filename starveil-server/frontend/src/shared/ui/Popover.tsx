import { useCallback, useEffect, useRef, useState, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import { useDismissable } from '@/shared/lib/useDismissable';

/**
 * 浮层定位原语：portal + 相对触发器的位置 + 视口边缘翻转。
 *
 * 这是 Popover / Dropdown / Tooltip 共用的底座，不是给业务直接用的组件。
 * 只负责"把面板放在触发器的哪一侧、放不下时翻到另一侧"，
 * 内容、交互语义（菜单/提示/表单）由上层决定。
 *
 * 为什么不用 floating-ui / radix：项目约束不引新依赖；
 * 这里只需要单轴对齐 + 翻转，用 getBoundingClientRect 足够。
 */

export type Placement = 'bottom-start' | 'bottom-end' | 'top-start' | 'top-end';

/** 面板与触发器之间的间距（px），8 是现有浮层的习惯值。 */
const OFFSET = 8;
/** 面板与视口边缘的最小留白。 */
const VIEWPORT_PADDING = 8;

type Rect = { top: number; left: number; width: number; height: number };

/**
 * 计算面板位置：先按 placement 放，放不下就翻到反侧。
 *
 * 返回 fixed 定位坐标（因为面板 portal 到 body，用视口坐标系）。
 */
function computePosition(
  trigger: Rect,
  panel: { width: number; height: number },
  placement: Placement,
): { top: number; left: number } {
  const [side, align] = placement.split('-') as ['top' | 'bottom', 'start' | 'end'];
  const viewportH = window.innerHeight;
  const viewportW = window.innerWidth;

  const spaceBelow = viewportH - (trigger.top + trigger.height);
  const spaceAbove = trigger.top;
  const needed = panel.height + OFFSET;

  // 竖直：首选侧放不下、且反侧更宽敞时才翻，否则保持原侧（宁可贴边裁一点）
  let actualSide = side;
  if (side === 'bottom' && spaceBelow < needed && spaceAbove > spaceBelow) {
    actualSide = 'top';
  } else if (side === 'top' && spaceAbove < needed && spaceBelow > spaceAbove) {
    actualSide = 'bottom';
  }

  const top =
    actualSide === 'bottom'
      ? trigger.top + trigger.height + OFFSET
      : trigger.top - panel.height - OFFSET;

  // 水平：start 左对齐触发器，end 右对齐；超出视口时收拢
  let left = align === 'start' ? trigger.left : trigger.left + trigger.width - panel.width;
  left = Math.min(Math.max(VIEWPORT_PADDING, left), viewportW - panel.width - VIEWPORT_PADDING);

  return { top: Math.max(VIEWPORT_PADDING, top), left };
}

export function PopoverPanel({
  open,
  onClose,
  anchorRef,
  placement = 'bottom-start',
  children,
  className = '',
  role,
  ariaLabel,
  minAnchorWidth = false,
}: {
  open: boolean;
  onClose: () => void;
  /** 触发器元素：面板相对它定位，点它不算"外部" */
  anchorRef: RefObject<HTMLElement | null>;
  placement?: Placement;
  children: ReactNode;
  className?: string;
  role?: string;
  ariaLabel?: string;
  /** 面板最小宽度跟随触发器（下拉菜单与表单对齐时用） */
  minAnchorWidth?: boolean;
}) {
  const panelRef = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ top: number; left: number; anchorWidth: number } | null>(null);

  const update = useCallback(() => {
    const anchor = anchorRef.current;
    const panel = panelRef.current;
    if (!anchor || !panel) return;
    const rect = anchor.getBoundingClientRect();
    const panelRect = panel.getBoundingClientRect();
    const placementPos = computePosition(
      { top: rect.top, left: rect.left, width: rect.width, height: rect.height },
      { width: panelRect.width, height: panelRect.height },
      placement,
    );
    setPos({ ...placementPos, anchorWidth: rect.width });
  }, [anchorRef, placement]);

  // 打开时测量一次，并在滚动/缩放时重算（面板是 fixed，不跟随文档流）
  useEffect(() => {
    if (!open) {
      setPos(null);
      return;
    }
    update();
    window.addEventListener('resize', update);
    window.addEventListener('scroll', update, true);
    return () => {
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', update, true);
    };
  }, [open, update]);

  useDismissable({ open, onDismiss: onClose, refs: [anchorRef, panelRef] });

  if (!open) return null;

  return createPortal(
    <div
      ref={panelRef}
      role={role}
      aria-label={ariaLabel}
      className={className}
      style={{
        position: 'fixed',
        top: pos?.top ?? -9999,
        left: pos?.left ?? -9999,
        // 首帧测量前不可见，避免面板在 (0,0) 闪一下
        visibility: pos ? 'visible' : 'hidden',
        zIndex: 1000,
        minWidth: minAnchorWidth ? pos?.anchorWidth : undefined,
      }}
    >
      {children}
    </div>,
    document.body,
  );
}
