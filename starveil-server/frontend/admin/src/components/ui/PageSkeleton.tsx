import { Skeleton } from './Skeleton';

/**
 * 概览页骨架。
 *
 * 只有概览页用：驾驶舱是 12 列栅格，瓦片尺寸与真实布局一致，
 * 数据到达时只换内容、布局不位移。
 *
 * 其他页面曾经也用骨架（表格 / 表单 / 三栏），后来全部删掉了：
 * 那些页面的骨架形状永远比真实内容"差一点"（列宽、断点、滚动条宽度），
 * 数据到达时反而会抖一下——比直接渲染空表更难接受。
 * 现在除这里之外，页面在加载时直接渲染自己的空状态。
 *
 * 依赖 Skeleton 的 `bg-tile2`：tile 与页面底色同级，深色主题下看不见。
 */
export function PageSkeleton() {
  return (
    <div
      role="status"
      aria-label="加载中"
      className="grid min-h-0 flex-1 auto-rows-auto grid-cols-1 gap-[var(--sf-space-3)] md:grid-cols-6 xl:grid-cols-12 xl:grid-rows-[minmax(0,1.32fr)_minmax(0,1fr)]"
    >
      <Skeleton className="col-span-full min-h-40 rounded-tile md:col-span-6 xl:col-span-4" />
      <Skeleton className="col-span-full min-h-40 rounded-tile md:col-span-3 xl:col-span-5" />
      <Skeleton className="col-span-full min-h-40 rounded-tile md:col-span-3 xl:col-span-3" />
      <Skeleton className="col-span-full min-h-40 rounded-tile xl:col-span-4" />
      <Skeleton className="col-span-full min-h-40 rounded-tile xl:col-span-8" />
    </div>
  );
}
