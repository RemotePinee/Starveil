/**
 * 批量审核操作条：表格里勾选之后出现在表格上方。
 *
 * 放在 pane-head 与 pane-body 之间，不塞进 pane-body：
 * .pane-body:has(.tbl-split) 是 flex + overflow:hidden，
 * 操作条作为它的兄弟才能让表格继续自己滚。
 */
export function ReviewBar({
  count,
  approve,
  reject,
  busy,
  onApprove,
  onReject,
  onDelete,
}: {
  /** 已选条数，同时用在确认文案与读屏提示里 */
  count: number;
  /** 通过侧文案：通过 / 显示。不传就不画这个按钮（片库这类非审核资源） */
  approve?: string;
  /** 拒绝侧文案：拒绝 / 屏蔽。不传就不画 */
  reject?: string;
  busy: boolean;
  onApprove?: () => void;
  onReject?: () => void;
  /** 配了批量删除的资源才传；不传就不画删除按钮 */
  onDelete?: () => void;
}) {
  return (
    <div
      role="group"
      aria-label="批量操作"
      className="flex flex-shrink-0 items-center gap-3 bg-tile2 px-4 py-2"
    >
      {/* 条数变了要让读屏播报出来，否则勾选后只有视觉反馈 */}
      <span role="status" className="text-xs font-semibold text-fg">
        已选 {count} 项
      </span>
      <span className="flex-1" />
      {busy ? <span className="text-xs text-fg3">处理中…</span> : null}
      {approve && onApprove ? (
        <button
          type="button"
          className="btn btn-primary btn-sm"
          disabled={busy}
          aria-label={`批量${approve}，共 ${count} 项`}
          onClick={onApprove}
        >
          批量{approve}
        </button>
      ) : null}
      {reject && onReject ? (
        <button
          type="button"
          className="btn btn-danger btn-sm"
          disabled={busy}
          aria-label={`批量${reject}，共 ${count} 项`}
          onClick={onReject}
        >
          批量{reject}
        </button>
      ) : null}
      {/* 删除不可恢复：文案与颜色都要和"拒绝"区分开，不能并排两颗一样的红按钮 */}
      {onDelete ? (
        <button
          type="button"
          className="btn btn-danger-quiet btn-sm"
          disabled={busy}
          aria-label={`批量删除，共 ${count} 项，删除后不可恢复`}
          onClick={onDelete}
        >
          批量删除
        </button>
      ) : null}
    </div>
  );
}
