import { useRef } from 'react';
import {
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { ChartHoverCard } from './ChartHoverCard';

/**
 * 收入趋势图（recharts）。
 *
 * 为什么换成 recharts：手搓的 AreaTrend 要自己处理坐标、刻度取整、tooltip、
 * 点和线的抗拉伸，每修一处都要重画一遍；recharts 把这些做成声明式配置，
 * 语义（金额还是笔数）只体现在 dataKey 与 formatter 上。
 *
 * 配色全部走项目令牌（var(--sf-*)），不引 shadcn 的 --color-* 体系：
 * 那套变量本项目没有，硬接会得到一片透明色。
 */

export type RevenuePoint = { label: string; value: number };

export function RevenueChart({
  points,
  seriesLabel,
  valuePrefix = '¥',
}: {
  points: RevenuePoint[];
  /** 序列名，用于 tooltip 与读屏文案 */
  seriesLabel: string;
  valuePrefix?: string;
}) {
  // 悬浮卡要用容器的视口位置换算坐标，所以自己拿一个 ref
  const hostRef = useRef<HTMLDivElement>(null);
  const max = points.reduce((acc, p) => Math.max(acc, p.value), 0);
  const summary = `${seriesLabel}：${points.length} 个数据点，最高 ${valuePrefix}${max.toFixed(2)}`;

  return (
    <div ref={hostRef} className="min-h-0 w-full flex-1" role="img" aria-label={summary}>
      <ResponsiveContainer width="100%" height="100%">
        <ComposedChart data={points} margin={{ top: 10, right: 6, left: 0, bottom: 0 }}>
          <defs>
            <linearGradient id="sf-revenue-fill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--sf-lime)" stopOpacity={0.18} />
              <stop offset="100%" stopColor="var(--sf-lime)" stopOpacity={0} />
            </linearGradient>
          </defs>

          {/* 只画横线：竖向网格在这么窄的卡里会把图切碎 */}
          <CartesianGrid strokeDasharray="4 8" stroke="var(--sf-line)" vertical={false} />

          <XAxis
            dataKey="label"
            axisLine={false}
            tickLine={false}
            tick={{ fontSize: 10, fill: 'var(--sf-fg3)' }}
            tickMargin={10}
            interval="preserveStartEnd"
            minTickGap={24}
          />

          <YAxis
            axisLine={false}
            tickLine={false}
            tick={{ fontSize: 10, fill: 'var(--sf-fg3)' }}
            tickMargin={6}
            width={46}
            // 金额一般是小数，刻度留 0 位就够了；单价级别的数据也不会超过两位
            tickFormatter={(value: number) => `${valuePrefix}${Math.round(value)}`}
          />

          <Tooltip
            // 同 InboundBars：portal 渲染，避免被卡片 overflow/圆角裁掉，靠边自动翻到左侧
            content={
              <ChartHoverCard
                hostRef={hostRef}
                format={(payload, label) => {
                  const raw = payload?.[0]?.payload?.value;
                  const amount = typeof raw === 'number' ? raw : Number(raw ?? 0);
                  // 同 InboundBars：优先数据点自带的 label，缺了才退回轴上的值
                  const rawLabel = payload?.[0]?.payload?.label ?? label;
                  const title = rawLabel === undefined || rawLabel === null ? '' : String(rawLabel);
                  return {
                    title,
                    rows: [{ name: seriesLabel, value: `${valuePrefix}${amount.toFixed(2)}` }],
                  };
                }}
              />
            }
            cursor={{ stroke: 'var(--sf-line)' }}
          />

          <Line
            type="monotone"
            dataKey="value"
            stroke="var(--sf-lime)"
            strokeWidth={2}
            fill="url(#sf-revenue-fill)"
            dot={{ r: 2.5, fill: 'var(--sf-lime)', strokeWidth: 0 }}
            activeDot={{ r: 5, fill: 'var(--sf-lime)', stroke: 'var(--sf-canvas)', strokeWidth: 2 }}
            isAnimationActive
            animationDuration={520}
          />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  );
}
