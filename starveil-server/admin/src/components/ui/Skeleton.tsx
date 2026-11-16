/**
 * 骨架块。
 *
 * 页面首次加载时用它铺出与真实内容同形的灰块，避免先渲染一屏 0 / 空态
 * 再被数据覆盖（用户看到的是"数据丢了"而不是"正在加载"）。
 *
 * 只做形状，不做动画细节：`animate-pulse` 是 Tailwind 内置，节奏全站一致。
 * 圆角与尺寸都由调用方给（rounded-tile / h-* / 列跨度），这里不预设——
 * 骨架必须和真实内容一样形状，否则数据到达时布局会跳。
 *
 * 不提供"整页骨架"组件：每个页面的栅格列跨度都不一样（驾驶舱 12 列、
 * 运营页带侧栏、编排页三栏），硬套一个通用容器反而会和真实布局对不上。
 * 各页面自己写容器，只复用这个块。
 */
export function Skeleton({ className = '' }: { className?: string }) {
  return <div aria-hidden className={`animate-pulse bg-tile ${className}`} />;
}
