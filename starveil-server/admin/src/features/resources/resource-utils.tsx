/** 通用资源页的纯函数工具：取数、建树、列判断、表单转换。 */
import { api } from '@/lib/api';
import type { ResourceConfig, StatusBadgeMap } from './schema';


export type Row = Record<string, unknown>;

/** 分页资源的默认每页条数。 */
export const PAGE_SIZE = 20;

export type RowsPayload = { list: Row[]; total: number };

/** searchEnabled 后端是否支持 wd：没写就以"是否分页"为准。 */
export function searchEnabled(cfg: ResourceConfig): boolean {
  return cfg.search ?? Boolean(cfg.paged);
}

/**
 * fetchRows 按配置拼查询串。
 *
 * 不支持分页的资源只发 limit（后端允许的上限），绝不发 page/wd——
 * 发了也不会生效，只会让页面以为自己在翻页。
 *
 * 状态筛选（审核队列只看待审）每次取数都带上，翻页同样生效：
 * 页面显式传 filter 时以它为准（用户可能在「全部」与某一档之间切过），
 * 值为空串表示「全部」，此时整个参数都不发。
 */
export async function fetchRows(
  cfg: ResourceConfig,
  opts: { page: number; keyword: string; signal?: AbortSignal; filter?: Record<string, string | number> },
): Promise<RowsPayload> {
  const p = new URLSearchParams();
  if (cfg.paged) {
    p.set('page', String(opts.page));
    p.set('limit', String(cfg.limit ?? PAGE_SIZE));
    if (searchEnabled(cfg) && opts.keyword) p.set('wd', opts.keyword);
  } else if (cfg.limit) {
    p.set('limit', String(cfg.limit));
  }
  for (const [key, value] of Object.entries(opts.filter ?? cfg.defaultFilter ?? {})) {
    if (value === '' || value === null || value === undefined) continue;
    p.set(key, String(value));
  }
  const qs = p.toString();

  const data = await api.get<{ list?: Row[]; total?: number }>(
    qs ? `${cfg.endpoint}?${qs}` : cfg.endpoint,
    { signal: opts.signal },
  );
  const list = data.list ?? [];
  return { list, total: data.total ?? list.length };
}

/**
 * useTree 把扁平列表排成"父 → 子"的顺序，并记下每行的层级深度。
 *
 * 只看一层父子（分类树实际就两级：顶级 + 子分类）。找不到父级的行当顶级处理，
 * 避免脏数据让整棵树消失。
 */
export function useTree(rows: Row[], treeKey?: string): { row: Row; depth: number }[] {
  if (!treeKey) return rows.map((row) => ({ row, depth: 0 }));

  const byParent = new Map<string, Row[]>();
  for (const r of rows) {
    const parent = String(r[treeKey] ?? '0');
    const bucket = byParent.get(parent);
    if (bucket) bucket.push(r);
    else byParent.set(parent, [r]);
  }

  const known = new Set(rows.map((r) => String(r.id ?? r[treeKey])));
  const out: { row: Row; depth: number }[] = [];

  const roots = rows.filter((r) => {
    const parent = String(r[treeKey] ?? 0);
    return parent === '0' || parent === '' || !known.has(parent);
  });
  for (const root of roots) {
    out.push({ row: root, depth: 0 });
    for (const child of byParent.get(String(root.id)) ?? []) out.push({ row: child, depth: 1 });
  }
  return out;
}

/** renderTreeName 名称列：子分类缩进并加一个 └ 前缀。 */
export function renderTreeName(row: Row) {
  const depth = Number(row.__depth ?? 0);
  const name = String(row.name ?? '');
  if (depth === 0) return name;
  return (
    <span className="text-fg2">
      <span aria-hidden className="mr-1 text-fg3">
        └
      </span>
      {name}
    </span>
  );
}

export function isNumericColumn(key: string): boolean {
  return ['id', 'amount', 'points', 'group_id', 'episodes', 'hits', 'sort', 'build', 'gray'].includes(key);
}

export function isStrongColumn(key: string): boolean {
  return ['name', 'title', 'username', 'order_no'].includes(key);
}

/** 表单值按字段类型转换成后端要的类型。 */
export function toBody(cfg: ResourceConfig, form: Row): Row {
  const body: Row = { ...form };
  for (const f of cfg.fields) {
    const v = body[f.key];
    if (f.type === 'number' && v !== undefined && v !== '' && v !== null) body[f.key] = Number(v);
  }
  return body;
}

/** renderValue 把详情里的嵌套值渲染成一行文本。 */
export function renderValue(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  if (Array.isArray(v)) return v.map((x) => (typeof x === 'object' ? JSON.stringify(x) : String(x))).join('、');
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v);
}

/**
 * renderBadge 状态列：命中映射就出徽章（中文标签 + 色调），没命中按原值显示。
 *
 * 色调来自 controls.css 的 .badge / .badge-ok / .badge-warn，
 * 底色与文字都是令牌混出来的，深色模式不需要另写一套。
 */
export function renderBadge(value: unknown, map: StatusBadgeMap) {
  const hit = map[String(value)];
  if (!hit) return <span className="text-fg3">{renderValue(value)}</span>;
  const tone = hit.tone === 'ok' ? 'badge badge-ok' : hit.tone === 'warn' ? 'badge badge-warn' : 'badge';
  return <span className={tone}>{hit.label}</span>;
}
