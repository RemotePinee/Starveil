import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import { Area, AreaChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { ChartHoverCard } from './ChartHoverCard';

/**
 * 近 7 天每日入库——平滑面积曲线（recharts）。
 *
 * 曲线与填充要**贴到卡片左右边缘**，而首尾数据点必须完整可见。
 * 这两件事靠两端补「幽灵点」+ 负 margin 实现：
 *
 *   1. 数据两端各补一个复制首/尾值的幽灵点：只参与画路径，不画点。
 *   2. 绘图区用负 margin 撑宽：margin = 16 - step（step = 内容区宽 / (n-1)），
 *      第 1 个与第 n 个真实点正好落在卡片内边距（16px）边界上，曲线与渐变
 *      多出的一段压进卡片圆角、由视口裁掉。
 *   3. 两端渐隐 mask 只保留 0.8%：更宽的渐隐带会把末尾那颗落点圆点吃掉一半
 *      （点半径 7、圆心距卡片边 16px，只剩 9px 余量）。
 *
 * 底部留 16px：零基线与卡片下沿之间留出落点，填充不会贴着卡片底边。
 * 曲线用 monotoneX：过点且不越过相邻点范围（natural 的过冲会把填充画到零线以下）。
 * 线条与填充固定纯黑（`--sf-chart-ink`）：卡片底色是品牌青柠、不随主题变，
 * 曲线也跟着主题换色只会一边清楚一边发灰。
 */

export type InboundPoint = { label: string; value: number };

/** 进图表的点：key 唯一（幽灵点与真实点的 label 会重复），label 只给 tooltip 用。 */
type PlotPoint = { key: string; label: string; value: number; last?: boolean };

/** 卡片内边距（Tile 的 px-4）与图表外层的 -mx-4 是同一个数，两处必须一起改。 */
const TILE_PAD = 16;

/** 底部留白：零基线与画布下沿之间留一段，落点圆点也完整可见。 */
const BOTTOM_ROOM = 16;

/** 最后一天落点：实心点 + 一圈淡光环。 */
const DOT_RADIUS = 3.2;
const DOT_HALO_RADIUS = 6;

/** 量容器实际宽度：负 margin 按像素算，纯 CSS 百分比表达不了。 */
function useHostWidth() {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return undefined;
    // 首次回调在 layout 之后、paint 之前，不会先按 0 宽闪一帧
    const observer = new ResizeObserver(([entry]) => setWidth(entry?.contentRect.width ?? 0));
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  return [ref, width] as const;
}

export function InboundBars({ points }: { points: InboundPoint[] }) {
  const shown = useMemo(() => points.slice(-7), [points]);
  const total = shown.reduce((sum, p) => sum + p.value, 0);
  const [hostRef, hostWidth] = useHostWidth();

  /*
   * 两端各补一个幽灵点（复制首/尾值）：只参与画路径，不画点、不占日期位。
   * useMemo 保住 data 引用：只是窗口拖动改宽度时，recharts 不该重播 720ms 动画。
   */
  const plot = useMemo<PlotPoint[]>(() => {
    const first = shown[0];
    const last = shown[shown.length - 1];
    if (!first || !last) return [];
    return [
      { key: 'ghost-l', label: first.label, value: first.value },
      ...shown.map((p, i) => ({
        key: `p${i}`,
        label: p.label,
        value: p.value,
        last: i === shown.length - 1,
      })),
      { key: 'ghost-r', label: last.label, value: last.value },
    ];
  }, [shown]);

  // 真实点间距：内容区宽度均分
  const gaps = Math.max(shown.length - 1, 1);
  const step = hostWidth > TILE_PAD * 2 ? (hostWidth - TILE_PAD * 2) / gaps : 0;
  // 负值：绘图区左右各溢出 step - TILE_PAD 一截，曲线与渐变就压进卡片内边距
  const bleed = TILE_PAD - step;

  return (
    <div
      ref={hostRef}
      className="relative h-full w-full"
      role="img"
      aria-label={`近 7 天每日入库趋势，合计 ${total} 部`}
    >
      {hostWidth > 0 && plot.length > 0 ? (
        <div className="chart-edge-fade absolute inset-0">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart
              data={plot}
              margin={{ top: 10, right: bleed, left: bleed, bottom: BOTTOM_ROOM }}
            >
              <defs>
                <linearGradient id="inbound-fill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="var(--sf-chart-ink)" stopOpacity={0.8} />
                  <stop offset="70%" stopColor="var(--sf-chart-ink)" stopOpacity={0.26} />
                  <stop offset="100%" stopColor="var(--sf-chart-ink)" stopOpacity={0} />
                </linearGradient>
              </defs>

              {/* 轴隐藏且高度归零：hide 只让它不画，仍可能占一份预留高度 */}
              <XAxis dataKey="key" hide height={0} />
              {/* 下界锁 0：填充的基点是零线，不会因为自动 domain 被抬到半空 */}
              <YAxis hide domain={[0, (max: number) => Math.ceil(max * 1.04)]} />

              <Tooltip
                content={
                  <ChartHoverCard
                    hostRef={hostRef}
                    format={(payload, label) => {
                      const raw = payload?.[0]?.payload?.value;
                      const amount = typeof raw === 'number' ? raw : Number(raw ?? 0);
                      const rawLabel = payload?.[0]?.payload?.label ?? label;
                      const title = typeof rawLabel === 'string' ? rawLabel : String(rawLabel ?? '');
                      return { title, rows: [{ name: '入库', value: `${amount} 部` }] };
                    }}
                  />
                }
                cursor={{ stroke: 'var(--sf-chart-ink)', strokeWidth: 1, strokeDasharray: '3 3', strokeOpacity: 0.55 }}
              />

              <Area
                type="monotoneX"
                dataKey="value"
                baseValue={0}
                stroke="var(--sf-chart-ink)"
                strokeWidth={2.4}
                fill="url(#inbound-fill)"
                isAnimationActive
                animationDuration={720}
                activeDot={{ r: 4, fill: 'var(--sf-chart-ink)', stroke: 'var(--sf-on-image)', strokeWidth: 1.5 }}
                dot={(props) => {
                  const { cx, cy, key, payload } = props as {
                    cx: number;
                    cy: number;
                    key: string;
                    payload?: PlotPoint;
                  };
                  // 只在最后一天标落点；其余点不画，悬停时由 activeDot 表达
                  if (!payload?.last) return <g key={key} />;
                  return (
                    <g key={key}>
                      <circle cx={cx} cy={cy} r={DOT_HALO_RADIUS} fill="var(--sf-chart-ink)" fillOpacity={0.18} />
                      <circle cx={cx} cy={cy} r={DOT_RADIUS} fill="var(--sf-chart-ink)" />
                    </g>
                  );
                }}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      ) : null}
    </div>
  );
}
