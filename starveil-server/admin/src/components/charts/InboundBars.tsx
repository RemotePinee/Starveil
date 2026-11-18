import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import { Area, AreaChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';

/**
 * 近 7 天每日入库——平滑曲线面积图（recharts）。
 *
 * 曲线要越过卡片内边距压到卡片左右边缘，但「点 / 悬停竖线」必须留在内容区。
 * 这两件事共用同一套坐标，只能靠两端补「幽灵点」把绘图区撑大：
 *
 *   1. 数据两端各补一个复制首/尾值的幽灵点：只参与画路径，不画点。
 *   2. 绘图区用负 margin 撑宽，让第 1 个与第 n 个真实点正好落在内边距边界
 *      （margin = 16 - step，step = (卡片宽 - 2×16) / (n-1)）。曲线与渐变于是
 *      多出 step-16 的一段压在卡片圆角里，压出去的部分由 SVG 视口裁掉。
 *   3. margin 要按像素算，所以这里自己量一遍容器宽度（见 useHostWidth）。
 *
 * 另外几个必须同时对上的点，任何一处错都会让填充停在半空：
 *   1. 图表区 absolute inset-0 —— 不用 h-full 一级级传高度，
 *      链路里任何一层没对准，ResponsiveContainer 就算矮一截。
 *   2. YAxis domain 下界压到 min*0.72 —— 放大曲线幅度；填充的基点是下界，
 *      baseValue 会被 clamp 到下界，所以面积仍然画到画布底部，不会留空。
 *   3. Area baseValue={0} —— 显式指定；domain 下界不为 0 时会被 clamp 到下界，填充仍到底。
 */

export type InboundPoint = { label: string; value: number };

/** 进图表的点：key 唯一（幽灵点与真实点的 label 会重复），label 只给 tooltip 用。 */
type PlotPoint = { key: string; label: string; value: number };

/** 卡片内边距（Tile 的 px-4）与图表外层的 -mx-4 是同一个数，三处必须一起改。 */
const TILE_PAD = 16;

/** 量容器实际宽度：负 margin 按像素算，纯 CSS 百分比表达不了。 */
function useHostWidth() {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return undefined;
    /* 首次回调在 layout 之后、paint 之前，所以不会先按 0 宽闪一帧 */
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
   * 幽灵点的 label 复用首尾日期，tooltip 在卡片最边上触发时仍显示得出日期；
   * XAxis 的 dataKey 用 key 而不是 label——label 会重复，让 recharts 走
   * 「按值找刻度」的分支会错位。
   *
   * useMemo 保住 data 引用：只是窗口拖动改宽度时，recharts 不该重播 720ms 动画。
   */
  const plot = useMemo<PlotPoint[]>(() => {
    const first = shown[0];
    const last = shown[shown.length - 1];
    if (!first || !last) return [];
    return [
      { key: 'ghost-l', label: first.label, value: first.value },
      ...shown.map((p, i) => ({ key: `p${i}`, label: p.label, value: p.value })),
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
        <>
          <div className="chart-edge-fade absolute inset-0">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={plot} margin={{ top: 10, right: bleed, left: bleed, bottom: 0 }}>
                <defs>
                  <linearGradient id="inbound-fill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="var(--sf-olive)" stopOpacity={0.8} />
                    <stop offset="70%" stopColor="var(--sf-olive)" stopOpacity={0.26} />
                    <stop offset="100%" stopColor="var(--sf-olive)" stopOpacity={0} />
                  </linearGradient>
                </defs>

                {/* 轴隐藏且高度归零：hide 只让它不画，仍可能占一份预留高度 */}
                <XAxis dataKey="key" hide height={0} />
                <YAxis
                  hide
                  domain={[(min: number) => Math.floor(min * 0.72), (max: number) => Math.ceil(max * 1.04)]}
                />

                <Tooltip
                  cursor={{ stroke: 'var(--sf-olive)', strokeWidth: 1, strokeDasharray: '3 3', strokeOpacity: 0.55 }}
                  formatter={(value) => {
                    const amount = typeof value === 'number' ? value : Number(value ?? 0);
                    return [`${amount} 部`, '入库'];
                  }}
                  labelFormatter={(_, payload) => {
                    const label = payload[0]?.payload?.label;
                    return typeof label === 'string' ? label : '';
                  }}
                  contentStyle={{
                    background: 'var(--sf-scrim)',
                    border: 'none',
                    borderRadius: 6,
                    padding: '5px 9px',
                    fontSize: 12,
                    color: 'var(--sf-on-image)',
                    boxShadow: 'none',
                  }}
                  labelStyle={{ color: 'var(--sf-on-image)', opacity: 0.62, marginBottom: 2, fontSize: 11 }}
                  itemStyle={{ color: 'var(--sf-on-image)', fontSize: 12 }}
                />

                <Area
                  /*
                   * monotoneX：x 方向单调的三次插值。
                   *
                   * 之前用 natural（自然样条），数据平缓时确实最圆润；但入库量是"某天突然
                   * 一批、其余为 0"的尖峰形态，natural 会在峰两侧向下过冲——实测曲线最低点
                   * 比零基线还低 26px，填充跟着漏到卡片底边，看起来像图表溢出了卡片。
                   * monotoneX 保证曲线不越过相邻两点构成的范围：非负数据永远不会画到零线以下。
                   */
                  type="monotoneX"
                  dataKey="value"
                  /* 显式基点，不让 recharts 推断 */
                  baseValue={0}
                  stroke="var(--sf-olive)"
                  strokeWidth={2.6}
                  fill="url(#inbound-fill)"
                  isAnimationActive
                  animationDuration={720}
                  activeDot={{ r: 4.5, fill: 'var(--sf-olive)', stroke: 'var(--sf-on-image)', strokeWidth: 1.5 }}
                  dot={(props) => {
                    const { cx, cy, index, key } = props as {
                      cx: number;
                      cy: number;
                      index: number;
                      key: string;
                    };
                    /* 曲线上不放点，只在最后一天标一个落点；首尾幽灵点在卡片外，同样不画 */
                    if (index !== shown.length) return <g key={key} />;
                    if (index < 1) return <g key={key} />;
                    if (index === shown.length) {
                      return (
                        <g key={key}>
                          <circle cx={cx} cy={cy} r={7} fill="var(--sf-olive)" fillOpacity={0.18} />
                          <circle cx={cx} cy={cy} r={3.2} fill="var(--sf-olive)" />
                        </g>
                      );
                    }
                    return <circle key={key} cx={cx} cy={cy} r={2.6} fill="var(--sf-olive)" />;
                  }}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </>
      ) : null}
    </div>
  );
}
