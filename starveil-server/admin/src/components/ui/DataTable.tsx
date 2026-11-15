/** 通用数据表格：表头吸顶、行高统一、空状态紧凑、列宽稳定。 */
export type Column<T> = {
  key: string;
  label: string;
  /** 数字列右对齐并等宽 */
  numeric?: boolean;
  /** 主字段加粗（片名、用户名这类） */
  strong?: boolean;
  /**
   * 固定列宽（Tailwind 宽度类，如 w-24）。
   *
   * 为什么要显式给：表格默认 auto 布局，某一列内容一换（active → disabled）
   * 整行其它列就会被推着位移，看起来像"抖了一下"。
   */
  width?: string;
  render?: (row: T) => React.ReactNode;
};

export function DataTable<T extends Record<string, unknown>>({
  columns,
  rows,
  idKey,
  empty = '暂无数据',
  actions,
  loading,
}: {
  columns: Column<T>[];
  rows: T[];
  idKey: string;
  empty?: string;
  loading?: boolean;
  actions?: (row: T) => React.ReactNode;
}) {
  const hasFixed = columns.some((c) => c.width) || Boolean(actions);
  return (
    <div className="overflow-x-auto">
      <table className={`tbl${hasFixed ? ' tbl-fixed' : ''}`}>
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c.key} className={[c.numeric ? 'num' : '', c.width ?? ''].join(' ').trim() || undefined}>
                {c.label}
              </th>
            ))}
            {actions ? <th className="actions w-32">操作</th> : null}
          </tr>
        </thead>
        <tbody>
          {loading ? (
            <tr>
              <td colSpan={columns.length + (actions ? 1 : 0)}>
                <div className="empty">加载中…</div>
              </td>
            </tr>
          ) : rows.length === 0 ? (
            <tr>
              <td colSpan={columns.length + (actions ? 1 : 0)}>
                <div className="empty">{empty}</div>
              </td>
            </tr>
          ) : (
            rows.map((row) => (
              <tr key={String(row[idKey])}>
                {columns.map((c) => (
                  <td
                    key={c.key}
                    className={
                      [c.numeric ? 'num' : c.strong ? 'strong' : '', c.width ?? ''].join(' ').trim() || undefined
                    }
                  >
                    {c.render ? c.render(row) : format(row[c.key])}
                  </td>
                ))}
                {actions ? <td className="actions">{actions(row)}</td> : null}
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  );
}

function format(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  if (typeof v === 'boolean') return v ? '是' : '否';
  return String(v);
}
