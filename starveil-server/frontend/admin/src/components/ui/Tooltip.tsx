/**
 * Tooltip：全局统一的悬浮提示。
 *
 * 不用原生 title：原生提示延迟长、样式跟系统、深色主题下刺眼，
 * 而且不能换行。这里自己画，浮在触发元素上方，支持键盘 focus 与 Esc 关闭。
 */
import { useId, useState, type ReactNode } from 'react';

export function Tooltip({ text, children }: { text: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  if (!text) return <>{children}</>;

  return (
    <span
      className="relative inline-flex min-w-0 max-w-full"
      onMouseEnter={() => setOpen(true)}
      onMouseLeave={() => setOpen(false)}
      onFocus={() => setOpen(true)}
      onBlur={() => setOpen(false)}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setOpen(false);
      }}
      aria-describedby={open ? id : undefined}
    >
      {children}
      {open ? (
        <span
          id={id}
          role="tooltip"
          className="pointer-events-none absolute bottom-full left-0 z-50 mb-1.5 w-max max-w-72 rounded-control bg-fg px-2.5 py-1.5 text-micro font-normal leading-relaxed text-canvas shadow-pop"
        >
          {text}
        </span>
      ) : null}
    </span>
  );
}
