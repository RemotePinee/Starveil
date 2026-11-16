import { Skeleton } from './Skeleton';

/**
 * 页面骨架：按后台三种页面形态各给一个变体。
 *
 * 为什么不是"全局一个转圈"：骨架屏的全部价值在于形状和真实内容一致——
 * 数据到达时只换内容、布局不位移。一个居中的 spinner 做不到这一点，
 * 它是"加载提示"，不是"骨架"。
 *
 * 为什么也不该每页手写：后台 17 个页面其实只有三种形态——
 * 表格列表（审核/资源/用户/订单）、表单详情（设置/发布/提现）、
 * 卡片网格（驾驶舱/编排）。把形态抽成变体，页面侧只留一行判断。
 *
 * 用法：
 *   if (loading) return <PageSkeleton variant="table" rows={8} />;
 *   if (loading) return <PageSkeleton variant="form" fields={5} />;
 *   if (loading) return <PageSkeleton variant="grid" />;
 */

const PANE = 'flex min-h-0 flex-1 flex-col rounded-tile bg-tile';
const HEAD = 'flex shrink-0 items-center gap-2 border-b border-line/60 px-[var(--sf-space-4)] py-[var(--sf-space-3)]';

/** 表格列表页：表头 + N 行等宽条，行高与真实表格一致。 */
function TableSkeleton({ rows }: { rows: number }) {
  return (
    <div className={PANE} role="status" aria-label="加载中">
      <div className={HEAD}>
        <Skeleton className="h-3.5 w-24" />
        <Skeleton className="ml-auto h-3.5 w-16" />
      </div>
      <div className="flex flex-col">
        {/* 表头行：比数据行矮，和真实 thead 一致 */}
        <div className="flex items-center gap-3 border-b border-line/40 px-[var(--sf-space-4)] py-2.5">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className={`h-2.5 ${i === 0 ? 'w-32' : 'w-20'}`} />
          ))}
        </div>
        {Array.from({ length: rows }, (_, i) => (
          <div
            key={i}
            className="flex items-center gap-3 border-b border-line/20 px-[var(--sf-space-4)]"
            /* 行高走令牌，和 .tbl tbody td 的 --sf-row-height 对齐，数据到达时不跳 */
            style={{ height: 'var(--sf-row-height)' }}
          >
            <Skeleton className="h-3 w-40" />
            <Skeleton className="h-3 w-16" />
            <Skeleton className="h-3 w-24" />
            <Skeleton className="ml-auto h-6 w-16 rounded-chip" />
          </div>
        ))}
      </div>
    </div>
  );
}

/** 表单详情页：标签 + 输入框成对出现。 */
function FormSkeleton({ fields }: { fields: number }) {
  return (
    <div className={PANE} role="status" aria-label="加载中">
      <div className={HEAD}>
        <Skeleton className="h-3.5 w-20" />
      </div>
      <div className="flex flex-col gap-[var(--sf-space-4)] px-[var(--sf-space-4)] py-[var(--sf-space-4)]">
        {Array.from({ length: fields }, (_, i) => (
          <div key={i} className="flex flex-col gap-2">
            <Skeleton className="h-2.5 w-16" />
            {/* 输入框高度与 .ctl 一致 */}
            <Skeleton className="h-[var(--sf-control-height)] w-full rounded-control" />
          </div>
        ))}
        <Skeleton className="h-[var(--sf-control-height)] w-28 rounded-pill" />
      </div>
    </div>
  );
}

/** 卡片网格页：驾驶舱那套 12 列栅格，列跨度与真实瓦片一致。 */
function GridSkeleton() {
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

/** 左右分栏页：左侧列表 + 右侧详情，编排页与采集页用。 */
function SplitSkeleton() {
  return (
    <div
      role="status"
      aria-label="加载中"
      className="grid min-h-0 flex-1 grid-cols-1 gap-[var(--sf-space-3)] md:grid-cols-[208px_minmax(0,1fr)] lg:grid-cols-[220px_minmax(0,1fr)_272px]"
    >
      <Skeleton className="min-h-40 rounded-tile" />
      <Skeleton className="hidden min-h-40 rounded-tile md:block" />
      <Skeleton className="hidden min-h-40 rounded-tile lg:block" />
    </div>
  );
}

export type SkeletonVariant = 'table' | 'form' | 'grid' | 'split';

export function PageSkeleton({
  variant = 'table',
  rows = 8,
  fields = 4,
}: {
  variant?: SkeletonVariant;
  rows?: number;
  fields?: number;
}) {
  switch (variant) {
    case 'form':
      return <FormSkeleton fields={fields} />;
    case 'grid':
      return <GridSkeleton />;
    case 'split':
      return <SplitSkeleton />;
    default:
      return <TableSkeleton rows={rows} />;
  }
}
