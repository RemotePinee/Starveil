import { useEffect, useRef, useState } from 'react';

/**
 * 通用数据表格：表头固定、表体独立滚动、行高统一、列宽稳定。
 *
 * 表头与表体是两张表：表体自己滚，滚动条从表头下方开始，不会盖住表头。
 * 两张表用同一份 colgroup + table-layout: fixed，列宽是定值，
 * 不依赖 JS 测量，首帧就是最终位置。
 */
export type Column<T> = {
  key: string;
  label: string;
  /** 数字列右对齐并等宽 */
  numeric?: boolean;
  /** 主字段加粗（片名、用户名这类） */
  strong?: boolean;
  /** 固定列宽（Tailwind 宽度类，如 w-24） */
  width?: string;
  render?: (row: T) => React.ReactNode;
};

/** Tailwind 宽度类 → 像素；认不出的忽略（该列平分剩余）。 */
const WIDTH_PX: Record<string, number> = {
  'w-14': 56,
  'w-16': 64,
  'w-20': 80,
  'w-24': 96,
  'w-28': 112,
  'w-32': 128,
};

function pxOf(cls?: string): number | undefined {
  if (!cls) return undefined;
  for (const key of cls.split(/\s+/)) {
    if (WIDTH_PX[key]) return WIDTH_PX[key];
  }
  return undefined;
}

function defaultWidth(key: string): number | undefined {
  if (key === 'id') return 84;
  if (key === 'status') return 120;
  return undefined;
}

const ACTIONS_WIDTH = 240;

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
  const colCount = columns.length + (actions ? 1 : 0);
  const widths = columns.map((c) => pxOf(c.width) ?? defaultWidth(c.key));

  /*
   * 表体滚动条只在真的溢出时才出现，所以表头的让位宽度也得跟着变：
   * 内容不溢出 → 0（不留空白），溢出 → 实际滚动条宽度。
   */
  const bodyRef = useRef<HTMLDivElement>(null);
  const [gutter, setGutter] = useState(0);
  useEffect(() => {
    const measure = () => {
      const el = bodyRef.current;
      if (!el) return;
      setGutter(el.offsetWidth - el.clientWidth);
    };
    measure();
    const ro = new ResizeObserver(measure);
    if (bodyRef.current) ro.observe(bodyRef.current);
    return () => ro.disconnect();
  }, [rows, columns, actions]);

  const colgroup = (
    <colgroup>
      {widths.map((w, i) => (
        <col key={i} style={w ? { width: w } : undefined} />
      ))}
      {actions ? <col style={{ width: ACTIONS_WIDTH }} /> : null}
    </colgroup>
  );

  return (
    <div className="tbl-split">
      <div className="tbl-head" style={{ paddingRight: gutter }}>
        <table className="tbl tbl-fixed">
          {colgroup}
          <thead>
            <tr>
              {columns.map((c) => (
                <th key={c.key} className={c.numeric ? 'num' : undefined}>
                  {c.label}
                </th>
              ))}
              {actions ? <th className="actions">操作</th> : null}
            </tr>
          </thead>
        </table>
      </div>

      <div className="tbl-body" ref={bodyRef}>
        <table className="tbl tbl-fixed">
          {colgroup}
          <tbody>
            {loading ? (
              <tr>
                <td colSpan={colCount}>
                  <div className="empty">加载中…</div>
                </td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={colCount}>
                  <div className="empty">{empty}</div>
                </td>
              </tr>
            ) : (
              rows.map((row) => (
                <tr key={String(row[idKey])}>
                  {columns.map((c) => (
                    <td
                      key={c.key}
                      className={c.numeric ? 'num' : c.strong ? 'strong' : undefined}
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
    </div>
  );
}

function format(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  if (typeof v === 'boolean') return v ? '是' : '否';
  return String(v);
}
