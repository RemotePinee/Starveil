import { Bar, BarChart, ResponsiveContainer, Tooltip, XAxis } from 'recharts';

/**
 * 近 14 天每日入库部数（recharts 柱状图）。
 *
 * 替代原来那排手写的 div 柱子：手写版要自己算峰值、百分比高度、逐根错开动画，
 * 而且 0 值那天还得单独兜一个最小高度；recharts 直接给 radius、动画和 tooltip。
 *
 * 压在主格的青柠底色上，所以柱子用近黑（--sf-ink），不加网格与 Y 轴——
 * 这排柱子是节奏感，不是精确读数，精确值靠 tooltip。
 */

export type InboundPoint = { label: string; value: number };

export function InboundBars({ points }: { points: InboundPoint[] }) {
  const total = points.reduce((sum, p) => sum + p.value, 0);

  return (
    <div
      className="h-full w-full"
      role="img"
      aria-label={`近 14 天每日入库，合计 ${total} 部`}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={points} margin={{ top: 2, right: 0, left: 0, bottom: 0 }} barCategoryGap="18%">
          {/* 只留最后一天作横轴锚点，其余日期靠 tooltip，避免又挤成一排小字 */}
          <XAxis dataKey="label" hide />
          <Tooltip
            cursor={{ fill: 'var(--sf-ink)', fillOpacity: 0.08 }}
            formatter={(value) => {
              const amount = typeof value === 'number' ? value : Number(value ?? 0);
              return [`${amount} 部`, '入库'];
            }}
            labelFormatter={(label) => `${label}`}
            contentStyle={{
              background: 'var(--sf-tile)',
              border: '1px solid var(--sf-line)',
              borderRadius: 8,
              padding: '5px 9px',
              fontSize: 11,
              color: 'var(--sf-fg)',
              boxShadow: 'var(--sf-shadow-pop)',
            }}
            labelStyle={{ color: 'var(--sf-fg3)', marginBottom: 2 }}
            itemStyle={{ color: 'var(--sf-fg)' }}
          />
          <Bar
            dataKey="value"
            fill="var(--sf-ink)"
            radius={[2, 2, 0, 0]}
            isAnimationActive
            animationDuration={520}
          />
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}
