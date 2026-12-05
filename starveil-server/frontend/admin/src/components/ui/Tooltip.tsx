/**
 * Tooltip：全局统一的悬浮提示。
 *
 * 不用原生 title：原生提示延迟长、样式跟系统、深色主题下刺眼，而且不能换行。
 *
 * 也不能在父元素里绝对定位：后台的 .pane、.tbl-body 都是 `overflow: hidden`，
 * 气泡会被裁成一条白边或干脆消失（封面列表头就踩过这次）。这里用 portal 渲染到
 * body + fixed 坐标，任何容器都裁不到它。
 *
 * 气泡向下弹：表头本身就贴着上方，向上弹会顶出视口。
 */
import { useId, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { Info } from '@phosphor-icons/react';

/** 气泡最大宽度。提示框不参与版式，所以不走间距令牌。 */
const MAX_W = 288;
/** 与触发元素下沿的间距。 */
const GAP = 6;
/** 视口左右各留的安全边距。 */
const EDGE = 8;

export function Tooltip({ text, children }: { text: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState({ left: 0, top: 0 });
  const ref = useRef<HTMLSpanElement>(null);
  const id = useId();
  if (!text) return <>{children}</>;

  const show = () => {
    const rect = ref.current?.getBoundingClientRect();
    if (rect) {
      // 贴着触发元素下沿；右边越界时往左收，别把气泡挤出视口
      setPos({
        left: Math.max(EDGE, Math.min(rect.left, window.innerWidth - MAX_W - EDGE)),
        top: rect.bottom + GAP,
      });
    }
    setOpen(true);
  };

  return (
    <span
      ref={ref}
      className="relative inline-flex min-w-0 max-w-full"
      onMouseEnter={show}
      onMouseLeave={() => setOpen(false)}
      onFocus={show}
      onBlur={() => setOpen(false)}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setOpen(false);
      }}
      aria-describedby={open ? id : undefined}
    >
      {children}
      {open
        ? createPortal(
            <span
              id={id}
              role="tooltip"
              style={{ left: pos.left, top: pos.top, maxWidth: MAX_W }}
              className="pointer-events-none fixed z-[999] w-max rounded-control bg-fg px-2.5 py-1.5 text-micro font-normal leading-relaxed text-canvas shadow-pop"
            >
              {text}
            </span>,
            document.body,
          )
        : null}
    </span>
  );
}

/** 表单标题 + 悬浮说明图标：复用全局 Tooltip，避免说明文案散落在输入框下面把表单撑长。 */
export function FieldLabel({
  label,
  hint,
  className = 'text-mini text-fg3',
}: {
  label: string;
  hint?: string;
  className?: string;
}) {
  return (
    <span className={`inline-flex items-center gap-1 ${className}`}>
      <span>{label}</span>
      {hint ? (
        <Tooltip text={hint}>
          <Info
            aria-label={`${label}说明`}
            className="size-3.5 shrink-0 cursor-help text-fg3 transition-colors hover:text-fg"
          />
        </Tooltip>
      ) : null}
    </span>
  );
}
