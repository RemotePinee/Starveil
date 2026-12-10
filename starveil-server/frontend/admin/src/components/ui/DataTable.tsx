import { useEffect, useRef, useState } from 'react';
import { Tooltip } from '@/components/ui/Tooltip';

/**
 * 通用数据表格：表头固定、表体独立滚动、行高统一、列宽稳定。
 *
 * 表头与表体是两张表：表体自己滚，滚动条从表头下方开始，不会盖住表头。
 * 两张表用同一份 colgroup + table-layout: fixed，列宽是定值，
 * 不依赖 JS 测量，首帧就是最终位置。
 *
 * 排序只在前端对当前页数据做（列表接口都没有 order 参数，不为排序改后端），
 * 三态循环：升 → 降 → 取消。列头是可点的 <button>，<th> 上带 aria-sort，
 * 排序状态变化时读屏能播报出来。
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
  /** 列头是否可点排序；默认 true，明确不该排的列写 false */
  sortable?: boolean;
  render?: (row: T) => React.ReactNode;
  /** 单元格被截断时，气泡里显示的完整文本；缺省用该列的原始值 */
  tooltip?: (row: T) => string;
  /**
   * 自定义列头节点（只对不可排序的列生效）。
   *
   * 封面类列要在表头挂悬浮说明（「Web 取横图 / App 取竖图」），而 label 是裸字符串。
   * 可排序列仍走 SortHeader，那里只认 label。
   */
  labelNode?: React.ReactNode;
};

type SortDir = 'asc' | 'desc';
type Sort = { key: string; dir: SortDir } | null;

/** Tailwind 宽度类 → 像素；认不出的忽略（该列平分剩余）。 */
const WIDTH_PX: Record<string, number> = {
  'w-14': 56,
  'w-16': 64,
  'w-20': 80,
  'w-24': 96,
  'w-28': 112,
  'w-32': 128,
  'w-36': 144,
  'w-40': 160,
  'w-44': 176,
  'w-48': 192,
  'w-56': 224,
  'w-64': 256,
  'w-72': 288,
  'w-80': 320,
};

/** 列宽：'27%' 这类百分比直接透传（随容器等比缩放），其余按 Tailwind 宽度类换算成 px。 */
function widthOf(cls?: string, key?: string): string | number | undefined {
  if (cls && cls.trim().endsWith('%')) return cls.trim();
  return pxOf(cls) ?? (key ? defaultWidth(key) : undefined);
}

function pxOf(cls?: string): number | undefined {
  if (!cls) return undefined;
  for (const key of cls.split(/\s+/)) {
    if (WIDTH_PX[key]) return WIDTH_PX[key];
  }
  return undefined;
}

/*
 * 默认列宽。
 *
 * id 收窄到 60：它是主键，最长也就 5-6 位，84 会让第一列左侧留一大片空白，
 * 整个表看起来像没对齐。状态列 120 是为了放下「已发布」这类中文标签加内边距。
 */
function defaultWidth(key: string): number | undefined {
  if (key === 'id') return 60;
  if (key === 'status') return 110;
  return undefined;
}

const ACTIONS_WIDTH = 240;

/**
 * Cell 让「被省略的单元格」自动带悬浮提示。
 *
 * 只在真的溢出时挂 Tooltip：没截断的格子不该弹气泡，否则鼠标划过整张表都在闪。
 * 溢出判定用 scrollWidth/clientWidth，并用 ResizeObserver 跟随面板拖宽拖窄。
 */
function Cell({ text, children }: { text: string; children: React.ReactNode }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [overflowing, setOverflowing] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setOverflowing(el.scrollWidth > el.clientWidth + 1);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [text]);
  const body = (
    <span ref={ref} className="block truncate">
      {children}
    </span>
  );
  return overflowing && text ? <Tooltip text={text}>{body}</Tooltip> : body;
}
/** 选择列宽：checkbox 14 + 表头 padding 28，落在列里不挤 */
const SELECT_WIDTH = 44;


/** 列头内容：可排序时包一层 button，箭头只是装饰（状态在 th 的 aria-sort 上）。 */
function SortHeader<T>({ column, sort, onSort }: { column: Column<T>; sort: Sort; onSort: (key: string) => void }) {
  const dir = sort?.key === column.key ? sort.dir : null;
  const glyph = dir === 'asc' ? '↑' : dir === 'desc' ? '↓' : '';
  return (
    <button
      type="button"
      onClick={() => onSort(column.key)}
      className="inline-flex cursor-pointer items-center gap-1 text-inherit hover:text-fg focus-visible:text-fg focus-visible:underline"
    >
      {column.label}
      {glyph ? (
        <span aria-hidden className="text-kicker text-lime">
          {glyph}
        </span>
      ) : null}
    </button>
  );
}

/** aria-sort 的取值：不可排序列不报（undefined），可排但当前没按它排报 none。 */
function ariaSortOf<T>(sort: Sort, column: Column<T>): 'ascending' | 'descending' | 'none' | undefined {
  if (column.sortable === false) return undefined;
  if (sort?.key !== column.key) return 'none';
  return sort.dir === 'asc' ? 'ascending' : 'descending';
}

/** 没传标题时用列名拼一句：读屏报「数据表：ID、片名、状态」比空表名有用。 */
function captionOf<T>(columns: Column<T>[]): string {
  const names = columns.map((c) => c.label).join('、');
  return names ? `数据表：${names}` : '数据表';
}

/**
 * 选择列：父组件持有选择状态（批量操作条要读它），
 * 表格只负责画 checkbox 与「全选本页」。
 */
export type DataTableSelection = {
  /** 已选中的主键（字符串化，与 row[idKey] 对齐） */
  selected: ReadonlySet<string>;
  onChange: (next: Set<string>) => void;
};

export function DataTable<T extends Record<string, unknown>>({
  columns,
  rows,
  idKey,
  empty = '暂无数据',
  actions,
  loading,
  caption,
  selectable,
  actionsWidth = ACTIONS_WIDTH,
}: {
  columns: Column<T>[];
  rows: T[];
  idKey: string;
  empty?: string;
  loading?: boolean;
  actions?: (row: T) => React.ReactNode;
  /** 表格标题，只给读屏（caption 用 sr-only 藏起来） */
  caption?: string;
  /** 单元格被截断时，气泡里显示的完整文本；缺省用该列的原始值 */
  tooltip?: (row: T) => string;
  /** 配置后首列出现 checkbox，表头是全选当前页；选择状态由父组件持有 */
  selectable?: DataTableSelection;
  /** 操作列宽度；按钮少的表可以收窄，把空间让给内容列 */
  actionsWidth?: number | string;
}) {
  const colCount = columns.length + (actions ? 1 : 0) + (selectable ? 1 : 0);

  const widths = columns.map((c) => widthOf(c.width, c.key));
  const [sort, setSort] = useState<Sort>(null);

  // rows 是 react-query 的缓存数组，排序前先复制，别把其它页的顺序排乱
  const shown = sort ? sortRows(rows, sort) : rows;
  const keys = rowKeys(shown, columns, idKey);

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

  /*
   * 选择按主键（idKey）算：批量接口只认 id，拼出来的行 key 提交不出去。
   * 没有主键的行不给勾——勾了也发不出去，反而让人以为能改。
   */
  const pickIds = shown.map((row) => {
    const id = row[idKey];
    return id === null || id === undefined || id === '' ? '' : String(id);
  });
  const pickable = pickIds.filter((id) => id !== '');
  const pickedSet = selectable?.selected;
  const allPicked = pickable.length > 0 && pickable.every((id) => pickedSet?.has(id) ?? false);
  const somePicked = !allPicked && pickable.some((id) => pickedSet?.has(id) ?? false);
  const allRef = useRef<HTMLInputElement>(null);

  // 半选只存在于 DOM 属性上（受控 checkbox 没有 indeterminate 这个 prop）
  useEffect(() => {
    if (allRef.current) allRef.current.indeterminate = somePicked;
  }, [somePicked]);

  const isPicked = (id: string) => id !== '' && (pickedSet?.has(id) ?? false);

  const toggleOne = (id: string) => {
    if (!selectable || id === '') return;
    const next = new Set(selectable.selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    selectable.onChange(next);
  };

  const togglePage = () => {
    if (!selectable) return;
    const next = new Set(selectable.selected);
    for (const id of pickable) {
      if (allPicked) next.delete(id);
      else next.add(id);
    }
    selectable.onChange(next);
  };

  const toggleSort = (key: string) => {
    setSort((cur) => {
      if (cur?.key !== key) return { key, dir: 'asc' };
      return cur.dir === 'asc' ? { key, dir: 'desc' } : null;
    });
  };

  const colgroup = (
    <colgroup>
      {selectable ? <col style={{ width: SELECT_WIDTH }} /> : null}
      {widths.map((w, i) => (
        <col key={i} style={w ? { width: w } : undefined} />
      ))}
      {actions ? <col style={{ width: actionsWidth }} /> : null}
    </colgroup>
  );

  return (
    <div className="tbl-split">
      <div className="tbl-head" style={{ paddingRight: gutter }}>
        <table className="tbl tbl-fixed">
          {colgroup}
          <thead>
            <tr>
              {selectable ? (
                <th scope="col" className="sel">

                  <input
                    ref={allRef}
                    type="checkbox"
                    aria-label="全选本页"
                    checked={allPicked}
                    disabled={pickable.length === 0}
                    onChange={togglePage}
                    className="h-3.5 w-3.5 cursor-pointer accent-lime disabled:cursor-not-allowed"
                  />
                </th>
              ) : null}
              {columns.map((c) => (
                <th
                  key={c.key}
                  scope="col"
                  className={c.numeric ? 'num' : undefined}
                  aria-sort={ariaSortOf(sort, c)}
                >
                  {c.sortable === false ? (c.labelNode ?? c.label) : <SortHeader column={c} sort={sort} onSort={toggleSort} />}
                </th>
              ))}
              {actions ? <th scope="col" className="actions">操作</th> : null}
            </tr>
          </thead>
        </table>
      </div>

      <div className="tbl-body" ref={bodyRef}>
        <table className="tbl tbl-fixed">
          <caption className="sr-only">{caption ?? captionOf(columns)}</caption>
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
              shown.map((row, i) => (
                <tr key={keys[i] ?? i}>
                  {selectable ? (
                    <td className="sel">
                      <input
                        type="checkbox"
                        aria-label={`选择第 ${i + 1} 行`}
                        checked={isPicked(pickIds[i] ?? '')}
                        disabled={!pickIds[i]}
                        onChange={() => toggleOne(pickIds[i] ?? '')}
                        className="h-3.5 w-3.5 cursor-pointer accent-lime disabled:cursor-not-allowed"
                      />
                    </td>
                  ) : null}
                  {columns.map((c) => (
                    <td
                      key={c.key}
                      className={c.numeric ? 'num' : c.strong ? 'strong' : undefined}
                    >
                      <Cell text={c.tooltip ? c.tooltip(row) : plainText(row[c.key])}>
                        {c.render ? c.render(row) : format(row[c.key])}
                      </Cell>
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

/** 只改显示顺序：空值沉底，两边都是数字按数值比，否则按中文本地化字符串比。 */
function sortRows<T extends Record<string, unknown>>(rows: T[], sort: NonNullable<Sort>): T[] {
  const factor = sort.dir === 'asc' ? 1 : -1;
  return rows.slice().sort((a, b) => factor * compareValues(a[sort.key], b[sort.key]));
}

/** plainText 把单元格原值转成气泡文案；null/undefined 不弹。 */
function plainText(value: unknown): string {
  if (value === null || value === undefined) return '';
  return String(value);
}

function compareValues(a: unknown, b: unknown): number {
  const vacantA = a === null || a === undefined || a === '';
  const vacantB = b === null || b === undefined || b === '';
  if (vacantA || vacantB) return vacantA === vacantB ? 0 : vacantA ? 1 : -1;
  const na = Number(a);
  const nb = Number(b);
  if (Number.isFinite(na) && Number.isFinite(nb)) return na - nb;
  return String(a).localeCompare(String(b), 'zh-Hans-CN');
}

/**
 * rowKeys 给每行算一个 key。
 *
 * 优先用主键；没有主键的资源（弹幕这类，后端下发字段里没有稳定 id）
 * 用整行可见字段拼，同内容的行再加出现序号——不会撞 key，排序翻页也不会整表重建。
 */
function rowKeys<T extends Record<string, unknown>>(rows: T[], columns: Column<T>[], idKey: string): string[] {
  const seen = new Map<string, number>();
  return rows.map((row) => {
    const primary = row[idKey];
    const base =
      primary === null || primary === undefined || primary === ''
        ? columns.map((c) => String(row[c.key] ?? '')).join('|')
        : String(primary);
    const dup = seen.get(base) ?? 0;
    seen.set(base, dup + 1);
    return dup === 0 ? base : `${base}#${dup}`;
  });
}

/*
 * 常见枚举值的中文词表。
 *
 * 列表直接渲染后端原始值时，`published` / `month` 会原样出现在表里——
 * 运营得记住每个英文单词的意思，而同一个词在不同表里含义必须一致。
 * 统一在这里翻译：加新枚举只加一行，所有列表页同时生效。
 *
 * 只翻译**明确是枚举**的词；影片名、用户名这类自由文本不会命中。
 * 需要更精细控制（徽章、链接）时，用 ColumnSpec.render 覆盖。
 */
const VALUE_TEXT: Record<string, string> = {
  // 通用状态
  published: '已发布',
  draft: '草稿',
  offline: '已下架',
  pending: '待审',
  approved: '已通过',
  rejected: '已拒绝',
  // 账号
  active: '正常',
  banned: '封禁',
  deleted: '已删除',
  // 订单
  paid: '已支付',
  unpaid: '未支付',
  refunded: '已退款',
  // 会员套餐周期
  day: '日卡',
  week: '周卡',
  month: '月卡',
  year: '年卡',
};

function format(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  if (typeof v === 'boolean') return v ? '是' : '否';
  const raw = String(v);
  return VALUE_TEXT[raw] ?? raw;
}
