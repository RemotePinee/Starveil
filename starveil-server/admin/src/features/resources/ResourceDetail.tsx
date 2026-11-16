import type { ReactNode } from 'react';

/**
 * 记录详情面板：把一行的所有字段平铺成 key / value。
 *
 * 从 ResourcePage 拆出来：那段文件已经贴着行数上限，而这块是纯展示，
 * 不持有任何状态，最容易整体搬走。
 */
export function ResourceDetail({
  detail,
  onClose,
  renderValue,
}: {
  detail: Record<string, unknown>;
  onClose: () => void;
  renderValue: (v: unknown) => ReactNode;
}) {
  return (
    <section className="pane">
      <div className="pane-head">
        <h3 className="text-sm font-semibold text-fg">详情</h3>
        <span className="flex-1" />
        <button type="button" className="btn btn-ghost" onClick={onClose}>
          关闭
        </button>
      </div>
      <div className="pane-body">
        <dl className="flex flex-col gap-2 p-4 text-sm">
          {Object.entries(detail).map(([k, v]) => (
            <div key={k} className="flex gap-2">
              <dt className="w-28 shrink-0 text-xs text-fg3">{k}</dt>
              <dd className="min-w-0 break-words text-fg2">{renderValue(v)}</dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  );
}
