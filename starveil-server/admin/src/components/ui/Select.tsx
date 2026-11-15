/**
 * Select：全站统一的下拉选择器。
 *
 * 原生 <select> 在深浅两套主题下都长得像系统控件（浅色是白底蓝高亮、
 * 深色是黑底白框），和后台的圆角/令牌体系完全不搭，所以这里自己实现：
 * 触发器是一个胶囊按钮，展开层用 tile2 面 + 阴影，键盘上下/回车/Esc 可用。
 */
import { useEffect, useRef, useState } from 'react';

export type SelectOption = { value: string; label: string };

export type SelectProps = {
  value: string;
  options: SelectOption[];
  onChange: (value: string) => void;
  ariaLabel?: string;
  className?: string;
  placeholder?: string;
  /** 紧凑模式：28px，用于编排页那种密集列表；默认与输入框同高 34px */
  compact?: boolean;
};

export function Select({ value, options, onChange, ariaLabel, className, placeholder, compact }: SelectProps) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const current = options.find((o) => o.value === value);

  // 点外部收起：后台里下拉经常覆盖在表格上，不收起会挡住点击
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, [open]);

  const commit = (index: number) => {
    const opt = options[index];
    if (!opt) return;
    onChange(opt.value);
    setOpen(false);
  };

  return (
    <div ref={box} className={`relative ${className ?? ''}`}>
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={ariaLabel}
        onClick={() => {
          setActive(Math.max(0, options.findIndex((o) => o.value === value)));
          setOpen((v) => !v);
        }}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            setOpen(true);
          }
        }}
        className={`flex w-full items-center gap-1.5 rounded-control bg-tile2 px-2.5 text-mini text-fg transition-colors hover:bg-soft ${
          compact ? 'h-7' : 'h-(--sf-control-height)'
        }`}
      >
        <span className={`min-w-0 flex-1 truncate text-left ${current ? '' : 'text-fg3'}`}>
          {current?.label ?? placeholder ?? '请选择'}
        </span>
        <span aria-hidden className={`text-kicker text-fg3 transition-transform ${open ? 'rotate-180' : ''}`}>
          ▾
        </span>
      </button>

      {open ? (
        <ul
          role="listbox"
          tabIndex={-1}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault();
              setActive((i) => Math.min(options.length - 1, i + 1));
            } else if (e.key === 'ArrowUp') {
              e.preventDefault();
              setActive((i) => Math.max(0, i - 1));
            } else if (e.key === 'Enter') {
              e.preventDefault();
              commit(active);
            } else if (e.key === 'Escape') {
              setOpen(false);
            }
          }}
          ref={(el) => el?.focus()}
          className={`absolute left-0 right-0 z-40 max-h-56 overflow-auto rounded-control bg-tile2 p-1 shadow-pop ${
            compact ? 'top-8' : 'top-9'
          }`}
        >
          {options.map((o, i) => (
            <li key={o.value}>
              <button
                type="button"
                role="option"
                aria-selected={o.value === value}
                onMouseEnter={() => setActive(i)}
                onClick={() => commit(i)}
                className={`flex w-full items-center rounded-tiny px-2 py-1.5 text-left text-mini transition-colors ${
                  i === active ? 'bg-tile text-fg' : 'text-fg2'
                } ${o.value === value ? 'font-semibold' : ''}`}
              >
                {o.label}
                {o.value === value ? <span className="ml-auto text-kicker text-lime">●</span> : null}
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
