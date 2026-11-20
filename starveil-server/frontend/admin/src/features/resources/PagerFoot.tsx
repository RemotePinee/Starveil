/**
 * 表格底部分页条。
 *
 * 从 ResourcePage 拆出来：它是纯展示 + 两个回调，不持有状态，
 * 留在页面文件里只会让那段代码贴着行数上限。
 */
export function PagerFoot({
  paged,
  page,
  pageCount,
  noPageHint,
  onPrev,
  onNext,
}: {
  paged: boolean;
  page: number;
  pageCount: number;
  noPageHint: string;
  onPrev: () => void;
  onNext: () => void;
}) {
  if (!paged) {
    return (
      <div className="pane-foot">
        <span className="text-xs text-fg3">{noPageHint}</span>
      </div>
    );
  }
  return (
    <div className="pane-foot">
      <button type="button" className="btn btn-ghost btn-sm" disabled={page <= 1} onClick={onPrev}>
        上一页
      </button>
      <button type="button" className="btn btn-ghost btn-sm" disabled={page >= pageCount} onClick={onNext}>
        下一页
      </button>
      <span className="text-xs text-fg3">
        第 {page} / {pageCount} 页
      </span>
    </div>
  );
}
