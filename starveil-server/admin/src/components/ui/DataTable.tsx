/**
 * 通用数据表格：表头吸顶、行高统一、空状态紧凑、列宽稳定。
 *
 * 表头与表体是两张表：表体自己滚动，滚动条从表头下方开始，
 * 不会像"整表放进滚动容器"那样压在表头那一行上。
 * 两张表的列宽靠测量同步——表头先按内容排版，再把它每列的
 * offsetWidth 写给表体的 colgroup，所以视觉上仍是同一条列线。
 */
import { useEffect, useRef, useState } from 'react';

export type Column<T> = {
  key: string;
  label: string;
  /** 数字列右对齐并等宽 */
  numeric?: boolean;
  /** 主字段加粗（片名、用户名这类） */
  strong?: boolean;
  /** 固定列宽（Tailwind 宽度类，如 w-24）。 */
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
  const headRef = useRef<HTMLTableElement>(null);
  const headWrapRef = useRef<HTMLDivElement>(null);
  const bodyWrapRef = useRef<HTMLDivElement>(null);
  const bodyRef = useRef<HTMLTableElement>(null);
  const [widths, setWidths] = useState<number[]>([]);
  const [scrollX, setScrollX] = useState(0);
  const [gutter, setGutter] = useState(0);

  /** 测量：表头列宽 + 表体滚动条宽度（有才留，没有就是 0）。 */
  useEffect(() => {
    const measure = () => {
      const head = headRef.current;
      const body = bodyWrapRef.current;
      if (!head || !body) return;
      const ths = Array.from(head.querySelectorAll('thead th'));
      setWidths(ths.map((th) => Math.round(th.getBoundingClientRect().width)));
      setGutter(body.offsetWidth - body.clientWidth);
    };
    measure();
    const ro = new ResizeObserver(measure);
    if (headWrapRef.current) ro.observe(headWrapRef.current);
    if (bodyWrapRef.current) ro.observe(bodyWrapRef.current);
    window.addEventListener('resize', measure);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', measure);
    };
  }, [rows, columns, actions]);

  const colCount = columns.length + (actions ? 1 : 0);

  return (
    <div className="tbl-split">
      {/* 表头：不滚动；右边留出表体滚动条的宽度，两张表右缘才对得上 */}
      <div className="tbl-head" ref={headWrapRef} style={{ paddingRight: gutter }}>
        <table className="tbl" ref={headRef} style={{ transform: `translateX(${-scrollX}px)` }}>
          <thead>
            <tr>
              {columns.map((c) => (
                <th
                  key={c.key}
                  className={[c.numeric ? 'num' : '', columnWidth(c)].join(' ').trim() || undefined}
                >
                  {c.label}
                </th>
              ))}
              {actions ? <th className="actions w-32">操作</th> : null}
            </tr>
          </thead>
        </table>
      </div>

      <div
        className="tbl-body"
        ref={bodyWrapRef}
        onScroll={(e) => setScrollX(e.currentTarget.scrollLeft)}
      >
        <table className="tbl tbl-fixed" ref={bodyRef}>
          {widths.length > 0 ? (
            <colgroup>
              {widths.map((w, i) => (
                <col key={i} style={{ width: w }} />
              ))}
            </colgroup>
          ) : null}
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
                      className={
                        [c.numeric ? 'num' : c.strong ? 'strong' : '', columnWidth(c)]
                          .join(' ')
                          .trim() || undefined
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
    </div>
  );
}

function format(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  if (typeof v === 'boolean') return v ? '是' : '否';
  return String(v);
}

/**
 * columnWidth 决定列的固定宽度。
 *
 * 表体是 fixed 布局、宽度由 colgroup 给，所以这里只给"要稳定的列"。
 */
function columnWidth<T extends Record<string, unknown>>(c: Column<T>): string {
  if (c.width) return c.width;
  if (c.key === 'id') return 'w-16';
  if (c.key === 'status') return 'w-28';
  return '';
}
