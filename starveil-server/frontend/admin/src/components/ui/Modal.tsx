/**
 * Modal：后台所有弹层的唯一实现（选片 / 选图 / 采集预览）。
 *
 * 三条硬约束，来自线上反馈：
 *
 * 1. **固定高度**。以前每个弹层都用 `max-h-*`，内容多少决定盒子高度：
 *    搜索时只剩一行「加载中…」，结果回来一下撑到 82vh，鼠标下的按钮会跑，
 *    看着像页面在抖。默认 `height="fixed"`，加载态与结果态占同一块地方。
 * 2. **全局挂载**。一律 portal 到 body，居中于视口；挂在页面容器里会被祖先的
 *    overflow / transform 裁切，滚动时还会跟着页面走。
 * 3. **键盘闭环**。Esc 关闭、Tab 在层内循环、关闭后焦点回到触发按钮、
 *    打开时锁住背后的滚动。三处弹层各写一遍必然走样，收敛到这里。
 *
 * 内容区自己滚（`min-h-0 flex-1 overflow-y-auto`），头/工具条/底栏不参与滚动。
 */
import { useCallback, useEffect, useId, useRef, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import { cn } from '@/lib/utils';

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

const WIDTH = {
  md: 'max-w-lg',
  lg: 'max-w-3xl',
  xl: 'max-w-5xl',
} as const;

export type ModalProps = {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  /** 标题后的计数之类（「24」「共 320 条」） */
  meta?: ReactNode;
  /** 头部右侧操作，内置的「关闭」排在最后 */
  actions?: ReactNode;
  /** 头部下方的工具条（搜索框、筛选器），不参与滚动 */
  toolbar?: ReactNode;
  /** 底栏（分页、采集按钮、说明文字），不参与滚动 */
  footer?: ReactNode;
  children: ReactNode;
  size?: keyof typeof WIDTH;
  /**
   * fixed：打开期间高度不变（选片器这类会切换 空/加载/结果 的弹层必须用它）；
   * auto：内容决定高度，上限 84vh（确认框这类内容固定的用）。
   */
  height?: 'fixed' | 'auto';
  /** 内容区额外类（默认不带内边距，表格类自己控制） */
  bodyClassName?: string;
  /**
   * 打开时先聚焦的元素。不给就落到面板里第一个可聚焦元素——
   * 而弹层头部第一个可聚焦的总是「关闭」，对搜索类弹窗是错的（一开就要打字）。
   */
  initialFocusRef?: RefObject<HTMLElement | null>;
};

export function Modal({
  open,
  onClose,
  title,
  meta,
  actions,
  toolbar,
  footer,
  children,
  size = 'lg',
  height = 'fixed',
  bodyClassName,
  initialFocusRef,
}: ModalProps) {
  const panelRef = useRef<HTMLDivElement>(null);
  const titleID = useId();
  /*
   * onClose 通常是父组件里的内联箭头函数，每次渲染都换身份。
   * 放进 ref，下面的键盘/焦点 effect 才能只依赖 open：否则父组件一重渲染
   * 焦点就会被搬回第一个按钮。
   */
  const closeRef = useRef(onClose);
  useEffect(() => {
    closeRef.current = onClose;
  });

  const focusables = useCallback(
    () =>
      [...(panelRef.current?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? [])].filter(
        (el) => !el.hasAttribute('disabled') && el.offsetParent !== null,
      ),
    [],
  );

  useEffect(() => {
    if (!open) return;
    // 通知其他浮层（如助手面板）让位：不改 Modal API，只发一个轻量事件
    document.dispatchEvent(new CustomEvent('app:modal-open'));
    // 记住是谁打开的：关闭后焦点要还回去，否则键盘用户被丢回页面顶部
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const panel = panelRef.current;
    (initialFocusRef?.current ?? focusables()[0])?.focus();

    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeRef.current();
        return;
      }
      if (e.key !== 'Tab') return;
      const items = focusables();
      const first = items[0];
      const last = items[items.length - 1];
      if (!first || !last) return;
      if (!panel?.contains(document.activeElement)) {
        e.preventDefault();
        first.focus();
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };

    // 锁住背后的滚动：弹层开着时滚轮/触摸还会把底下的表格推走
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.body.style.overflow = prevOverflow;
      opener?.focus();
    };
  }, [open, focusables]);

  if (!open) return null;

  return createPortal(
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/70 p-4 sm:p-6">
      {/* 遮罩是按钮而不是 div：点击关闭也要能被键盘访问到（tabIndex=-1 只挡 Tab） */}
      <button
        type="button"
        aria-label="关闭"
        tabIndex={-1}
        className="absolute inset-0 cursor-default"
        onClick={onClose}
      />
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleID}
        className={cn(
          'relative z-10 flex w-full flex-col overflow-hidden rounded-card bg-tile shadow-pop',
          WIDTH[size],
          // 固定高度：加载态 / 空态 / 结果态三者的盒子完全一致，切换时不跳
          height === 'fixed' ? 'h-[min(84vh,780px)]' : 'max-h-[84vh]',
        )}
      >
        <div className="flex flex-shrink-0 items-center gap-2 border-b border-soft px-4 py-3">
          <h3 id={titleID} className="shrink-0 truncate text-sm font-bold text-fg">
            {title}
          </h3>
          {meta ? <span className="shrink-0 font-mono text-kicker text-fg3">{meta}</span> : null}
          <span className="flex-1" />
          {actions}
          <button type="button" className="btn btn-ghost btn-sm" onClick={onClose}>
            关闭
          </button>
        </div>

        {toolbar ? (
          <div className="flex flex-shrink-0 items-center gap-2 border-b border-soft px-4 py-2">
            {toolbar}
          </div>
        ) : null}

        <div className={cn('min-h-0 flex-1 overflow-y-auto', bodyClassName)}>{children}</div>

        {footer ? (
          <div className="flex flex-shrink-0 items-center gap-2 border-t border-soft px-4 py-3">
            {footer}
          </div>
        ) : null}
      </div>
    </div>,
    document.body,
  );
}
