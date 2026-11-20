import { useEffect, useMemo, useRef } from 'react';
import type { Danmu } from '@/shared/api/types';

/**
 * 弹幕画布。
 *
 * 刻意做成无状态渲染：位置只由「当前播放秒数」算出来，不维护飞行动画队列。
 * 这样拖动进度条、暂停、切集之后画面天然是对的，不用手动清理残留弹幕。
 * 待审弹幕不上屏（后端只回给作者本人），避免用户以为已经发出去。
 */

const LANES = 8;
const TRAVEL_SEC = 7;
const FIXED_SEC = 4;
/** 底部留给原生控制条，弹幕不压在上面。 */
const CONTROL_RESERVE = 72;

type Props = {
  items: Danmu[];
  timeRef: { current: number };
};

type Paint = { color: string; alpha: number };

/** 服务端颜色是 #RRGGBB 或 #AARRGGBB；8 位按 ARGB 拆透明度。 */
function toPaint(raw: string): Paint {
  const value = raw.trim();
  if (/^#[0-9a-fA-F]{6}$/.test(value)) return { color: value, alpha: 1 };
  if (/^#[0-9a-fA-F]{8}$/.test(value)) {
    const alpha = Number.parseInt(value.slice(1, 3), 16) / 255;
    return { color: `#${value.slice(3)}`, alpha };
  }
  return { color: 'white', alpha: 1 };
}

/** 给每条滚动弹幕分一条不重叠的泳道，按时间顺序贪心分配。 */
function assignLanes(items: Danmu[]): Map<number, number> {
  const map = new Map<number, number>();
  const freeAt = Array.from<number>({ length: LANES }).fill(Number.NEGATIVE_INFINITY);
  const ordered = [...items].sort((a, b) => a.danmaku_time - b.danmaku_time);
  for (const item of ordered) {
    let lane = freeAt.findIndex((value) => value <= item.danmaku_time);
    if (lane < 0) lane = freeAt.indexOf(Math.min(...freeAt));
    freeAt[lane] = item.danmaku_time + TRAVEL_SEC;
    map.set(item.danmaku_id, lane);
  }
  return map;
}

export function DanmakuLayer({ items, timeRef }: Props) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const lanes = useMemo(() => assignLanes(items), [items]);
  const visible = useMemo(() => items.filter((item) => !item.pending), [items]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const context = canvas.getContext('2d');
    if (!context) return;

    let frame = 0;
    const draw = () => {
      frame = requestAnimationFrame(draw);
      const rect = canvas.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) return;
      const dpr = window.devicePixelRatio || 1;
      if (canvas.width !== Math.round(rect.width * dpr) || canvas.height !== Math.round(rect.height * dpr)) {
        canvas.width = Math.round(rect.width * dpr);
        canvas.height = Math.round(rect.height * dpr);
      }
      context.setTransform(dpr, 0, 0, dpr, 0, 0);
      context.clearRect(0, 0, rect.width, rect.height);

      const now = timeRef.current;
      const size = Math.max(14, Math.round(rect.width / 64));
      context.font = `600 ${size}px "Noto Sans SC", sans-serif`;
      context.textBaseline = 'middle';

      const area = Math.max(size * 2, rect.height - CONTROL_RESERVE);
      const laneHeight = area / LANES;

      for (const item of visible) {
        const age = now - item.danmaku_time;
        if (age < 0) continue;
        const paint = toPaint(item.danmaku_color);
        context.globalAlpha = paint.alpha * (item.danmaku_type === 0 ? 0.92 : 0.85);
        context.fillStyle = paint.color;

        if (item.danmaku_type === 1 || item.danmaku_type === 2) {
          if (age > FIXED_SEC) continue;
          context.textAlign = 'center';
          const y = item.danmaku_type === 1 ? laneHeight * 1.5 : area - laneHeight * 1.5;
          context.fillText(item.danmaku_text, rect.width / 2, y);
          continue;
        }

        if (age > TRAVEL_SEC) continue;
        const width = context.measureText(item.danmaku_text).width;
        const progress = age / TRAVEL_SEC;
        const x = rect.width - progress * (rect.width + width);
        const lane = lanes.get(item.danmaku_id) ?? 0;
        context.textAlign = 'left';
        context.fillText(item.danmaku_text, x, laneHeight * (lane + 0.5));
      }
      context.globalAlpha = 1;
    };

    frame = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(frame);
  }, [lanes, timeRef, visible]);

  return <canvas ref={canvasRef} className="pointer-events-none absolute inset-0 size-full" aria-hidden />;
}
