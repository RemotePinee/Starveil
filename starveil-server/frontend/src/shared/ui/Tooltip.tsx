import { cloneElement, useId, useRef, useState, type ReactElement } from 'react';
import { PopoverPanel, type Placement } from './Popover';

/**
 * 全局 Tooltip：hover / focus 时显示简短提示。
 *
 * 契约（Ui设计 + 架构）：
 * - portal 到 body，避免被 overflow 裁切；
 * - hover、focus 打开；blur、Escape、pointer leave 关闭；
 * - 触发器必须有可访问名称；Tooltip 通过 aria-describedby 关联；
 * - 只做提示，不承载点击操作，不代替必要文字；
 * - 只用现有 token（浮层底色、圆角、阴影、字号）。
 */

type TooltipProps = {
  content: React.ReactNode;
  children: ReactElement;
  side?: 'top' | 'bottom' | 'left' | 'right';
  /** 悬停多久后出现（ms），默认 300；键盘 focus 立即显示 */
  delay?: number;
};

const PLACEMENT: Record<NonNullable<TooltipProps['side']>, Placement> = {
  top: 'top-start',
  bottom: 'bottom-start',
  left: 'top-start',
  right: 'top-start',
};

/** 触发器元素上需要透传的事件与属性。 */
type TriggerProps = {
  ref?: (node: HTMLElement | null) => void;
  onPointerEnter?: (event: React.PointerEvent) => void;
  onPointerLeave?: (event: React.PointerEvent) => void;
  onFocus?: (event: React.FocusEvent) => void;
  onBlur?: (event: React.FocusEvent) => void;
  'aria-describedby'?: string;
};

export function Tooltip({ content, children, side = 'top', delay = 300 }: TooltipProps) {
  const id = useId();
  const anchorRef = useRef<HTMLElement | null>(null);
  const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const [open, setOpen] = useState(false);

  const show = (immediate = false) => {
    clearTimeout(timerRef.current);
    if (immediate) {
      setOpen(true);
      return;
    }
    timerRef.current = setTimeout(() => setOpen(true), delay);
  };

  const hide = () => {
    clearTimeout(timerRef.current);
    timerRef.current = undefined;
    setOpen(false);
  };

  // 把 ref 与事件挂到唯一子元素上：Tooltip 不额外包一层 DOM，
  // 否则会破坏 flex/grid 布局（比如顶栏图标之间）。
  const trigger = children as ReactElement<TriggerProps>;

  const setAnchor = (node: HTMLElement | null) => {
    anchorRef.current = node;
    trigger.props.ref?.(node);
  };

  return (
    <>
      {cloneElement(trigger, {
        ref: setAnchor,
        'aria-describedby': open ? id : trigger.props['aria-describedby'],
        onPointerEnter: (event: React.PointerEvent) => {
          trigger.props.onPointerEnter?.(event);
          show();
        },
        onPointerLeave: (event: React.PointerEvent) => {
          trigger.props.onPointerLeave?.(event);
          hide();
        },
        onFocus: (event: React.FocusEvent) => {
          trigger.props.onFocus?.(event);
          show(true);
        },
        onBlur: (event: React.FocusEvent) => {
          trigger.props.onBlur?.(event);
          hide();
        },
      })}
      <PopoverPanel
        open={open}
        onClose={hide}
        anchorRef={anchorRef}
        placement={PLACEMENT[side]}
        role="tooltip"
        className="pointer-events-none max-w-xs rounded-control bg-overlay px-2.5 py-1.5 text-micro leading-5 text-primary shadow-[var(--sf-shadow-card)]"
      >
        <span id={id}>{content}</span>
      </PopoverPanel>
    </>
  );
}
