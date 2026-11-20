/**
 * 图表悬浮卡（recharts 自定义 Tooltip）。
 *
 * 为什么不用默认 Tooltip：
 * 1. 入库图外层有 `.chart-edge-fade`（两端渐隐 mask），Tooltip 是它的后代，
 *    鼠标靠近两端时卡片自己也被 mask 淡掉——看起来"显示不全"；
 * 2. 卡片本身 `overflow: hidden` + 圆角，Tooltip 靠近边缘会被裁。
 *
 * 所以这里渲染到 body（portal）+ `position: fixed`，彻底跳出所有裁剪/遮罩；
 * 位置自己算：默认放在光标右上方，右侧不够就翻到左边，上方不够就落到下方，
 * 最后再夹进视口，保证任何位置都能完整看见。
 */
import { useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

export type HoverRow = { name: string; value: string };
export type HoverContent = { title: string; rows: HoverRow[] };

/** recharts 传给 content 的字段里我们真正用到的那几个。 */
export type HoverCardProps = {
  active?: boolean;
  coordinate?: { x: number; y: number };
  payload?: Array<{ payload?: Record<string, unknown> }>;
  label?: string | number;
  /** 图表外层容器：坐标以它左上角为原点 */
  hostRef: React.RefObject<HTMLDivElement | null>;
  /** 把 recharts 的 payload 收敛成标题 + 若干行 */
  format: (payload: HoverCardProps['payload'], label: HoverCardProps['label']) => HoverContent;
};

const GAP = 12;
const EDGE = 8;

export function ChartHoverCard({ active, coordinate, payload, label, hostRef, format }: HoverCardProps) {
  const cardRef = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);

  useLayoutEffect(() => {
    if (!active || !coordinate) {
      setPos(null);
      return;
    }
    const host = hostRef.current?.getBoundingClientRect();
    const card = cardRef.current;
    if (!host || !card) return;

    const w = card.offsetWidth;
    const h = card.offsetHeight;
    // 光标的视口坐标：图表容器原点 + 图表内坐标
    const cx = host.left + coordinate.x;
    const cy = host.top + coordinate.y;

    // 右侧放不下就翻到光标左边；夹进视口，避免窄屏两侧都不够时贴边跑出去
    let left = cx + GAP;
    if (left + w > window.innerWidth - EDGE) left = cx - w - GAP;
    left = Math.max(EDGE, Math.min(left, window.innerWidth - w - EDGE));

    // 上方优先；上方不够就落到下方
    let top = cy - h - GAP;
    if (top < EDGE) top = cy + GAP;
    top = Math.max(EDGE, Math.min(top, window.innerHeight - h - EDGE));

    setPos({ left, top });
  }, [active, coordinate, payload, hostRef]);

  if (!active || !coordinate) return null;
  const content = format(payload, label);
  if (!content.rows.length && !content.title) return null;

  return createPortal(
    <div
      ref={cardRef}
      className="chart-hover-card"
      role="status"
      aria-live="polite"
      style={{
        left: pos?.left ?? 0,
        top: pos?.top ?? 0,
        // 第一帧还没量到尺寸时不闪：先隐藏，量完再显示
        visibility: pos ? 'visible' : 'hidden',
      }}
    >
      {content.title ? <div className="chart-hover-card__title">{content.title}</div> : null}
      {content.rows.map((row) => (
        <div key={row.name} className="chart-hover-card__row">
          <span className="chart-hover-card__name">{row.name}</span>
          <span className="chart-hover-card__value">{row.value}</span>
        </div>
      ))}
    </div>,
    document.body,
  );
}
