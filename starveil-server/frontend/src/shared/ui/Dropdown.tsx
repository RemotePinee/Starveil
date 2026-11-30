import { cloneElement, useRef, useState, type ReactElement, type KeyboardEvent } from 'react';
import { PopoverPanel, type Placement } from './Popover';
import { cn } from '@/shared/lib/cn';

/**
 * 全局 Dropdown：菜单/选择语义（不是 Popover）。
 *
 * 契约（Ui设计 + 架构）：
 * - `aria-haspopup`、`aria-expanded`、选项选中态完整；
 * - 上下键移动、Home/End、Enter/Space 选择、Escape 关闭并还原焦点；
 * - portal + 视口边缘翻转/收拢 + 外部点击关闭（PopoverPanel 已实现）；
 * - 原生表单提交场景需要隐藏 input，本组件不假装支持非受控。
 *
 * 与 Popover 的区别：Dropdown 有明确的"选项列表"语义与键盘导航；
 * 色板、二维码这类任意内容是 Popover，不是 Dropdown。
 */

export type DropdownItem = {
  value: string;
  label: React.ReactNode;
  disabled?: boolean;
};

type DropdownProps = {
  items: DropdownItem[];
  value?: string;
  onChange?: (value: string) => void;
  trigger: ReactElement<{ className?: string }>;
  placement?: Placement;
  ariaLabel?: string;
  /**
   * 根节点撑满父容器宽度（表单里和输入框对齐时用）。
   * 默认 inline-flex 是内容宽，触发器的 w-full 会因此失效。
   */
  fullWidth?: boolean;
};

export function Dropdown({
  items,
  value,
  onChange,
  trigger,
  placement = 'bottom-start',
  ariaLabel,
  fullWidth = false,
}: DropdownProps) {
  const anchorRef = useRef<HTMLSpanElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);

  const enabledIndexes = items
    .map((item, index) => (item.disabled ? -1 : index))
    .filter((index) => index >= 0);

  function openMenu() {
    const current = items.findIndex((item) => item.value === value && !item.disabled);
    setActive(current >= 0 ? current : (enabledIndexes[0] ?? 0));
    setOpen(true);
  }

  function move(delta: number) {
    if (enabledIndexes.length === 0) return;
    const pos = enabledIndexes.indexOf(active);
    const next = (pos + delta + enabledIndexes.length) % enabledIndexes.length;
    setActive(enabledIndexes[next]!);
  }

  function choose(index: number) {
    const item = items[index];
    if (!item || item.disabled) return;
    onChange?.(item.value);
    setOpen(false);
    // 焦点还原到触发器：键盘用户选完继续在原位操作
    anchorRef.current?.querySelector<HTMLElement>('[data-dropdown-trigger]')?.focus();
  }

  function onListKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        move(1);
        break;
      case 'ArrowUp':
        event.preventDefault();
        move(-1);
        break;
      case 'Home':
        event.preventDefault();
        setActive(enabledIndexes[0] ?? 0);
        break;
      case 'End':
        event.preventDefault();
        setActive(enabledIndexes[enabledIndexes.length - 1] ?? 0);
        break;
      case 'Enter':
      case ' ':
        event.preventDefault();
        choose(active);
        break;
      case 'Escape':
        event.preventDefault();
        setOpen(false);
        anchorRef.current?.querySelector<HTMLElement>('[data-dropdown-trigger]')?.focus();
        break;
      default:
        break;
    }
  }

  // 触发器的原 className 需要保留（业务样式），fullWidth 时再追加 flex-1
  const triggerClassName =
    typeof trigger.props.className === 'string' ? trigger.props.className : '';

  return (
    <span ref={anchorRef} className={fullWidth ? 'flex w-full' : 'inline-flex'}>
      {cloneElement(trigger, {
        'aria-haspopup': 'listbox',
        'aria-expanded': open,
        'data-dropdown-trigger': '',
        onClick: () => (open ? setOpen(false) : openMenu()),
        // fullWidth 时触发器作为 flex item 撑满根节点，否则 w-full 只是内容宽
        ...(fullWidth ? { className: cn(triggerClassName, 'flex-1') } : {}),
      } as Record<string, unknown>)}
      <PopoverPanel
        open={open}
        onClose={() => setOpen(false)}
        anchorRef={anchorRef}
        placement={placement}
        minAnchorWidth={fullWidth}
        role="listbox"
        ariaLabel={ariaLabel}
        className="min-w-40 rounded-panel bg-elevated p-1 shadow-[var(--sf-shadow-soft)]"
      >
        <div ref={listRef} onKeyDown={onListKeyDown} tabIndex={-1}>
          {items.map((item, index) => {
            const selected = item.value === value;
            const highlighted = index === active;
            return (
              <button
                key={item.value}
                type="button"
                role="option"
                aria-selected={selected}
                disabled={item.disabled}
                onClick={() => choose(index)}
                onPointerEnter={() => !item.disabled && setActive(index)}
                className={cn(
                  'flex w-full items-center justify-between gap-3 rounded-control px-3 py-2 text-left text-body transition-colors',
                  item.disabled
                    ? 'cursor-not-allowed text-tertiary opacity-60'
                    : highlighted
                      ? 'bg-overlay text-primary'
                      : 'text-secondary hover:bg-overlay hover:text-primary',
                )}
              >
                <span className="min-w-0 truncate">{item.label}</span>
                {selected ? <span aria-hidden>✓</span> : null}
              </button>
            );
          })}
        </div>
      </PopoverPanel>
    </span>
  );
}
