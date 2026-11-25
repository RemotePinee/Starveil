/** 通用资源页的纯函数工具：取数、建树、列判断、表单转换。 */
import { api } from '@/lib/api';
import type { Field, ResourceConfig, StatusBadgeMap } from './schema';


export type Row = Record<string, unknown>;

/** 分页资源的默认每页条数。 */
export const PAGE_SIZE = 20;

export type RowsPayload = { list: Row[]; total: number };

/**
 * 把字段按 section 切成若干块，让「权限」这类会持续增加的一批开关自成一组。
 *
 * 只合并**相邻**的同名 section：schema 里插入新权限时，只要它落在权限那一段里，
 * 就会自动并进同一个区块，不用改任何渲染代码。
 */
export function groupFields(fields: Field[]): { section?: string; fields: Field[] }[] {
  const out: { section?: string; fields: Field[] }[] = [];
  for (const field of fields) {
    const last = out.at(-1);
    if (last && last.section === field.section) {
      last.fields.push(field);
      continue;
    }
    out.push({ section: field.section, fields: [field] });
  }
  return out;
}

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
/**
 * toBody 把表单值转成后端要的类型。
 *
 * 两个转换：
 *   - number 字段：input 永远是字符串，不转会被 Go 的 int 字段拒成「请求体不是合法 JSON」；
 *   - select 字段：选项值可能带类型（api_type 的 0/1/2 是 int），
 *     控件层统一按字符串渲染，回写时按**选项声明的类型**还原，
 *     而不是一律转数字——状态类选项（published/draft）必须保持字符串。
 */
export function toBody(cfg: ResourceConfig, form: Row): Row {
  const body: Row = { ...form };
  for (const f of cfg.fields) {
    const v = body[f.key];
    if (v === undefined || v === '' || v === null) continue;
    if (f.type === 'number') {
      body[f.key] = Number(v);
      continue;
    }
    if (f.type === 'switch') {
      /*
       * 开关控件回写的是布尔，后端字段却有 int 与 bool 两种。
       * 不还原就是 400「请求体不是合法 JSON」：播放器页关掉「解析」后保存失败，
       * 就是因为 `need_parse` 是 int 而这边发了 false。
       */
      const on = v === true || v === '1' || v === 1;
      body[f.key] = f.switchAs === 'bool' ? on : (on ? 1 : 0);
      continue;
    }
    if (f.type === 'select') {
      const hit = f.options?.find((o) => String(o.value) === String(v));
      if (hit) body[f.key] = hit.value;
    }
  }
  return body;
}

/**
 * 新建时表单的初值：下拉取第一项、开关取关、数字留空。
 *
 * 之前是空对象，没点过下拉的 select 会以空串提交——播放器页的「状态」就这样
 * 一路传到后端，被 validateStatus 判成"非法状态"，运营看到的是"保存失败"，
 * 而他其实什么都没改。默认值与界面显示保持一致，提交就不用再生造值。
 */
export function initialForm(cfg: ResourceConfig): Row {
  const form: Row = {};
  for (const f of cfg.fields) {
    if (f.type === 'select') {
      form[f.key] = f.options?.[0]?.value ?? '';
    } else if (f.type === 'switch') {
      form[f.key] = f.switchAs === 'bool' ? false : 0;
    }
  }
  return form;
}

/** renderValue 把详情里的嵌套值渲染成一行文本。 */
/**
 * 常见枚举值的中文词表。
 *
 * 后台列表直接渲染后端的原始值，`published` / `month` 这类会原样出现在表里——
 * 运营得记住每个英文单词什么意思，而且同一个词在不同资源页含义必须一致。
 * 统一在这里翻译：加新枚举只加一行，所有列表页同时生效。
 *
 * 只翻译**明确是枚举**的词；影片名、用户名这类自由文本不会被命中。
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

export function renderValue(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  if (Array.isArray(v)) return v.map((x) => (typeof x === 'object' ? JSON.stringify(x) : String(x))).join('、');
  if (typeof v === 'object') return JSON.stringify(v);
  const raw = String(v);
  return VALUE_TEXT[raw] ?? raw;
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
