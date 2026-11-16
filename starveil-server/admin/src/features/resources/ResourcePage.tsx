import { useCallback, useEffect, useState } from 'react';
import { DataTable } from '@/components/ui/DataTable';
import { FieldControl } from '@/components/ui/FieldControl';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { ApiError, AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';
import { RESOURCES, type ResourceConfig, type RowAction } from './schema';

type Row = Record<string, unknown>;

/** 新建时的空表单；"加子类"会在此基础上带上 parent_id。 */
const EMPTY_FORM: Row = {};

/** 通用资源页：左侧表格 + 右侧编辑面板，全部走真接口。 */
export function ResourcePage({ name }: { name: keyof typeof RESOURCES }) {
  const cfg = RESOURCES[name] as ResourceConfig;
  const [authed, setAuthed] = useState(true);
  const [rows, setRows] = useState<Row[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [keyword, setKeyword] = useState('');
  const [form, setForm] = useState<Row>({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [detail, setDetail] = useState<Record<string, unknown> | null>(null);
  // 行内操作反馈：当前选中行、待确认删除的行、正在删除的行、成功提示
  const [selectedID, setSelectedID] = useState<string | null>(null);
  const [confirmID, setConfirmID] = useState<string | null>(null);
  const [busyID, setBusyID] = useState<string | null>(null);
  const [notice, setNotice] = useState('');

  const pageSize = 20;
  const editable = !cfg.readonly;

  const load = useCallback(async () => {
    const p = new URLSearchParams();
    if (cfg.paged) {
      p.set('page', String(page));
      p.set('limit', String(pageSize));
      if (keyword) p.set('wd', keyword);
    }
    const qs = p.toString();
    setLoading(true);
    try {
      const res = await api.get<{ list: Row[]; total?: number }>(qs ? `${cfg.endpoint}?${qs}` : cfg.endpoint);
      setRows(res.list ?? []);
      setTotal(res.total ?? (res.list ?? []).length);
      setAuthed(true);
      setError('');
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    } finally {
      setLoading(false);
    }
  }, [cfg.endpoint, cfg.paged, page, keyword]);

  useEffect(() => {
    void load();
  }, [load]);

  async function save() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post(cfg.endpoint, toBody(cfg, form));
      setForm({});
      setSelectedID(null);
      setNotice('已保存');
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  }

  /** 行内动作：POST 到配置的路径，成功后刷新列表。 */
  async function runRowAction(a: RowAction, row: Row) {
    if (a.confirm && !window.confirm(a.confirm)) return;
    setError('');
    setNotice('');
    try {
      await api.post(a.path, a.body(row));
      setNotice(`${a.label}成功`);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : `${a.label}失败`);
    }
  }

  async function remove(id: unknown) {
    const key = String(id);
    setBusyID(key);
    setError('');
    setNotice('');
    try {
      await api.del(`${cfg.endpoint}/${key}`);
      setNotice('已删除');
      setConfirmID(null);
      if (selectedID === key) {
        setForm({});
        setSelectedID(null);
      }
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '删除失败');
    } finally {
      setBusyID(null);
    }
  }

  async function openDetail(id: string) {
    if (!cfg.detailPath) return;
    try {
      setDetail(await api.get<Record<string, unknown>>(`${cfg.detailPath}?id=${id}`));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '详情加载失败');
    }
  }

  useAuthGuard(authed);

  // 层级列表：父在前、子紧随其后并标注深度（分类树）
  const ordered = useTree(rows, cfg.treeKey);
  const nameByID = new Map(ordered.map((n) => [String(n.row[cfg.idKey]), String(n.row.name ?? '')]));

  const pageCount = Math.max(1, Math.ceil(total / pageSize));

  return (
    <div className={`workbench${editable ? ' with-side' : ''}`}>
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">{cfg.title}</h2>
          <span className="badge">{total}</span>
          {error ? <span className="text-xs text-tomato">{error}</span> : null}
          {notice ? (
            <span role="status" className="truncate text-xs text-success">
              {notice}
            </span>
          ) : null}
          <span className="flex-1" />
          {cfg.paged ? (
            <input
              className="ctl ctl-search"
              placeholder="搜索"
              value={keyword}
              onChange={(e) => {
                setPage(1);
                setKeyword(e.target.value);
              }}
            />
          ) : null}
          {editable ? (
            <button type="button" className="btn btn-primary" onClick={() => setForm({})}>
              新增
            </button>
          ) : null}
        </div>

        <div className="pane-body">
          <DataTable
            idKey={cfg.idKey}
            rows={ordered.map((n) => ({ ...n.row, __depth: n.depth })) as Record<string, unknown>[]}
            loading={loading}
            columns={cfg.columns.map((c) => {
              const base = {
                key: c.key,
                label: c.label,
                numeric: isNumericColumn(c.key),
                strong: isStrongColumn(c.key),
              };
              // 只有真正需要自定义渲染的列才挂 render：
              // 挂了 render 却返回 undefined 会把默认格式化短路掉，单元格变空白。
              if (cfg.treeKey && c.key === 'name') {
                return { ...base, render: (row: Record<string, unknown>) => renderTreeName(row) };
              }
              if (cfg.treeKey && c.key === cfg.treeKey) {
                return {
                  ...base,
                  render: (row: Record<string, unknown>) => nameByID.get(String(row[c.key])) ?? '—',
                };
              }
              return base;
            })}
            actions={(row) => {
              const acts = cfg.rowActions?.filter((a) => !a.when || a.when(row)) ?? [];
              return (
              <>
                {cfg.rowActions && acts.length === 0 ? (
                  <span className="row-act-muted">—</span>
                ) : null}
                {acts.map((a) => (
                  <button
                    key={a.label}
                    type="button"
                    className="row-act mr-1"
                    onClick={() => void runRowAction(a, row)}
                  >
                    {a.label}
                  </button>
                ))}
                {cfg.detailPath ? (
                  <button
                    type="button"
                    className="row-act"
                    onClick={() => void openDetail(String(row[cfg.idKey]))}
                  >
                    详情
                  </button>
                ) : null}
                {editable ? (
                  <>
                    {cfg.treeKey && Number(row.__depth ?? 0) === 0 ? (
                      <button
                        type="button"
                        className="row-act ml-1"
                        onClick={() => {
                          setForm({ ...EMPTY_FORM, [cfg.treeKey as string]: row[cfg.idKey] });
                          setSelectedID(null);
                          setNotice(`正在为「${String(row.name ?? '')}」新建子类`);
                        }}
                      >
                        加子类
                      </button>
                    ) : null}
                    <button
                      type="button"
                      aria-pressed={selectedID === String(row[cfg.idKey])}
                      className="row-act ml-1 aria-pressed:bg-tile2 aria-pressed:text-fg"
                      onClick={() => {
                        setForm(row);
                        setSelectedID(String(row[cfg.idKey]));
                        setNotice(`正在编辑「${String(row.name ?? '')}」`);
                      }}
                    >
                      编辑
                    </button>
                    {confirmID === String(row[cfg.idKey]) ? (
                      <button
                        type="button"
                        className="ml-1 rounded-chip bg-tomato px-2 py-1 text-xs font-semibold text-ink"
                        disabled={busyID === String(row[cfg.idKey])}
                        onClick={() => void remove(row[cfg.idKey])}
                        onBlur={() => setConfirmID(null)}
                      >
                        {busyID === String(row[cfg.idKey]) ? '删除中…' : '确认删除'}
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="row-act row-act-danger ml-1"
                        onClick={() => {
                          setConfirmID(String(row[cfg.idKey]));
                          setNotice('再点一次「确认删除」才会删除');
                        }}
                      >
                        删除
                      </button>
                    )}
                  </>
                ) : null}
              </>
              );
            }}
          />
        </div>

        {cfg.paged ? (
          <div className="pane-foot">
            <button
              type="button"
              className="btn btn-ghost h-7"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              上一页
            </button>
            <button
              type="button"
              className="btn btn-ghost h-7"
              disabled={page >= pageCount}
              onClick={() => setPage((p) => p + 1)}
            >
              下一页
            </button>
            <span className="text-xs text-fg3">
              第 {page} / {pageCount} 页
            </span>
          </div>
        ) : null}
      </section>

      {editable ? <SplitHandle target="side" /> : null}

      {detail ? (
        <section className="pane">
          <div className="pane-head">
            <h3 className="text-sm font-semibold text-fg">详情</h3>
            <span className="flex-1" />
            <button type="button" className="btn btn-ghost" onClick={() => setDetail(null)}>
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
      ) : null}

      {editable ? (
        <section className="pane">
          <div className="pane-head">
            <h3 className="text-sm font-semibold text-fg">{form[cfg.idKey] ? '编辑' : '新增'}</h3>
            {selectedID ? (
              <span className="truncate text-xs text-fg3">
                当前：{String(form.name ?? form.title ?? `#${selectedID}`)}
              </span>
            ) : null}
          </div>
          <div className="pane-body">
            <div className="flex flex-col gap-3 p-4">
              {cfg.fields.map((f) => (
                <FieldControl
                  key={f.key}
                  field={f}
                  value={form[f.key]}
                  onChange={(v) => setForm((prev) => ({ ...prev, [f.key]: v }))}
                />
              ))}
            </div>
          </div>
          <div className="pane-foot">
            <button type="button" className="btn btn-ghost" onClick={() => setForm({})}>
              清空
            </button>
            <span className="flex-1" />
            <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
              {busy ? '保存中…' : '保存'}
            </button>
          </div>
        </section>
      ) : null}
    </div>
  );
}

/**
 * useTree 把扁平列表排成"父 → 子"的顺序，并记下每行的层级深度。
 *
 * 只看一层父子（分类树实际就两级：顶级 + 子分类）。找不到父级的行当顶级处理，
 * 避免脏数据让整棵树消失。
 */
function useTree(rows: Row[], treeKey?: string): { row: Row; depth: number }[] {
  if (!treeKey) return rows.map((row) => ({ row, depth: 0 }));

  const byParent = new Map<string, Row[]>();
  for (const row of rows) {
    const parent = String(row[treeKey] ?? 0);
    const list = byParent.get(parent) ?? [];
    list.push(row);
    byParent.set(parent, list);
  }

  const known = new Set(rows.map((r) => String(r.id ?? r[treeKey])));
  const out: { row: Row; depth: number }[] = [];

  const roots = rows.filter((r) => {
    const parent = String(r[treeKey] ?? 0);
    return parent === '0' || parent === '' || !known.has(parent);
  });
  for (const root of roots) {
    out.push({ row: root, depth: 0 });
    for (const child of byParent.get(String(root.id)) ?? []) {
      out.push({ row: child, depth: 1 });
    }
  }
  return out;
}

/** renderTreeName 名称列：子分类缩进并加一个 └ 前缀。 */
function renderTreeName(row: Row) {
  const depth = Number(row.__depth ?? 0);
  const name = String(row.name ?? '');
  if (depth === 0) return name;
  return (
    <span className="inline-flex items-center gap-1">
      <span aria-hidden className="text-fg3">
        └
      </span>
      <span className="pl-1">{name}</span>
    </span>
  );
}

function isNumericColumn(key: string): boolean {
  return ['id', 'amount', 'points', 'group_id', 'episodes', 'hits', 'sort', 'build', 'gray'].includes(key);
}

function isStrongColumn(key: string): boolean {
  return ['name', 'title', 'username', 'order_no'].includes(key);
}

/** 表单值按字段类型转换成后端要的类型。 */
function toBody(cfg: ResourceConfig, form: Row): Row {
  const body: Row = { ...form };
  for (const f of cfg.fields) {
    const raw = body[f.key];
    if (f.type === 'number') body[f.key] = Number(raw ?? 0) || 0;
    if (f.type === 'switch') body[f.key] = raw === true || raw === '1' || raw === 1;
    if (f.key === 'vod_ids') {
      body[f.key] = String(raw ?? '')
        .split(',')
        .map((s) => Number(s.trim()))
        .filter((n) => Number.isInteger(n) && n > 0);
    }
  }
  return body;
}

/** renderValue 把详情里的嵌套值渲染成一行文本。 */
function renderValue(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  if (Array.isArray(v)) {
    if (v.length === 0) return '—';
    return v
      .map((item) =>
        typeof item === 'object' && item !== null
          ? Object.values(item as Record<string, unknown>).join(' / ')
          : String(item),
      )
      .join(' / ');
  }
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v);
}
