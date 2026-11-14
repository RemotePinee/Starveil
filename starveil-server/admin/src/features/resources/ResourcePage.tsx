import { useCallback, useEffect, useState } from 'react';
import { LoginPage } from '@/features/auth/LoginPage';
import { ApiError, AuthError, api } from '@/lib/api';
import { RESOURCES, type Field, type ResourceConfig } from './schema';

type Row = Record<string, unknown>;

/** 通用资源页：按 schema 渲染列表 + 表单，全部走真接口。 */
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

  const pageSize = 20;

  const query = useCallback(() => {
    const p = new URLSearchParams();
    if (cfg.paged) {
      p.set('page', String(page));
      p.set('limit', String(pageSize));
      if (keyword) p.set('wd', keyword);
    }
    const qs = p.toString();
    return qs ? `${cfg.endpoint}?${qs}` : cfg.endpoint;
  }, [cfg.endpoint, cfg.paged, page, keyword]);

  const load = useCallback(async () => {
    setError('');
    try {
      const res = await api.get<{ list: Row[]; total?: number }>(query());
      setRows(res.list ?? []);
      setTotal(res.total ?? (res.list ?? []).length);
      setAuthed(true);
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    }
  }, [query]);

  useEffect(() => {
    void load();
  }, [load]);

  async function save() {
    setBusy(true);
    setError('');
    try {
      const body = toBody(cfg, form);
      await api.post(cfg.endpoint, body);
      await load();
      setForm({});
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: unknown) {
    setBusy(true);
    try {
      await api.del(`${cfg.endpoint}/${String(id)}`);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '删除失败');
    } finally {
      setBusy(false);
    }
  }

  if (!authed) return <LoginPage onSuccess={() => void load()} />;

  const editable = !cfg.readonly;

  return (
    <div className="bento">
      <section className="flex min-h-0 flex-col gap-3 lg:col-span-8">
        <div className="flex items-center gap-2">
          <h2 className="text-sm font-semibold text-fg2">{cfg.title}</h2>
          <span className="font-mono text-xs text-fg3">共 {total}</span>
          <span className="flex-1" />
          {cfg.paged ? (
            <input
              value={keyword}
              onChange={(e) => {
                setPage(1);
                setKeyword(e.target.value);
              }}
              placeholder="搜索"
              className="h-7 w-40 rounded-control bg-tile px-2 text-sm text-fg outline-none"
            />
          ) : null}
          {editable ? (
            <button
              type="button"
              onClick={() => setForm({})}
              className="h-7 rounded-pill bg-tile px-3 text-sm font-bold text-fg2 hover:bg-tile2"
            >
              新增
            </button>
          ) : null}
        </div>

        {error ? <p className="rounded-chip bg-tomato px-2 py-1 text-xs text-ink">{error}</p> : null}

        <div className="min-h-0 flex-1 overflow-auto rounded-tile bg-tile">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs text-fg3">
                {cfg.columns.map((c) => (
                  <th key={c.key} className="whitespace-nowrap px-3 py-2 font-normal">
                    {c.label}
                  </th>
                ))}
                {editable ? <th className="px-3 py-2" /> : null}
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={String(row[cfg.idKey])} className="border-t border-tile2">
                  {cfg.columns.map((c) => (
                    <td key={c.key} className="whitespace-nowrap px-3 py-1.5 text-fg2">
                      {renderCell(row[c.key])}
                    </td>
                  ))}
                  {editable ? (
                    <td className="whitespace-nowrap px-3 py-1.5 text-right">
                      <button
                        type="button"
                        onClick={() => setForm(row)}
                        className="rounded-chip px-2 py-0.5 text-xs text-fg2 hover:bg-tile2"
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        onClick={() => void remove(row[cfg.idKey])}
                        className="ml-1 rounded-chip px-2 py-0.5 text-xs text-tomato hover:bg-tomato hover:text-ink"
                      >
                        删除
                      </button>
                    </td>
                  ) : null}
                </tr>
              ))}
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={cfg.columns.length + 1} className="px-3 py-6 text-center text-fg3">
                    暂无数据
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>

        {cfg.paged ? (
          <div className="flex items-center gap-2 text-xs text-fg3">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="h-6 rounded-chip bg-tile px-2 disabled:opacity-40"
            >
              上一页
            </button>
            <span>
              第 {page} 页 / 共 {Math.max(1, Math.ceil(total / pageSize))} 页
            </span>
            <button
              type="button"
              disabled={page * pageSize >= total}
              onClick={() => setPage((p) => p + 1)}
              className="h-6 rounded-chip bg-tile px-2 disabled:opacity-40"
            >
              下一页
            </button>
          </div>
        ) : null}
      </section>

      {editable ? (
        <section className="flex min-h-0 flex-col gap-2 rounded-tile bg-tile p-3 lg:col-span-4">
          <h3 className="text-sm font-bold text-fg">{form[cfg.idKey] ? '编辑' : '新增'}</h3>
          <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto">
            {cfg.fields.map((f) => (
              <FieldInput
                key={f.key}
                field={f}
                value={form[f.key]}
                onChange={(v) => setForm((prev) => ({ ...prev, [f.key]: v }))}
              />
            ))}
          </div>
          <button
            type="button"
            onClick={() => void save()}
            disabled={busy}
            className="h-8 rounded-pill bg-lime text-sm font-bold text-ink disabled:opacity-40"
          >
            {busy ? '保存中…' : '保存'}
          </button>
        </section>
      ) : null}
    </div>
  );
}

function FieldInput({
  field,
  value,
  onChange,
}: {
  field: Field;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const text = value === undefined || value === null ? '' : String(value);

  if (field.type === 'select') {
    return (
      <label className="flex flex-col gap-1 text-xs text-fg3">
        {field.label}
        <select
          value={text}
          onChange={(e) => onChange(e.target.value)}
          className="h-8 rounded-control bg-tile2 px-2 text-sm text-fg outline-none"
        >
          <option value="">—</option>
          {field.options?.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </label>
    );
  }

  if (field.type === 'switch') {
    const on = value === true || value === '1' || value === 1;
    return (
      <label className="flex items-center justify-between text-xs text-fg3">
        {field.label}
        <button
          type="button"
          role="switch"
          aria-checked={on}
          onClick={() => onChange(!on)}
          className={`h-5 w-9 rounded-pill ${on ? 'bg-lime' : 'bg-tile2'}`}
        >
          <span
            className={`block h-4 w-4 rounded-pill bg-canvas ${on ? 'translate-x-4' : 'translate-x-0.5'}`}
          />
        </button>
      </label>
    );
  }

  if (field.type === 'textarea') {
    return (
      <label className="flex flex-col gap-1 text-xs text-fg3">
        {field.label}
        <textarea
          value={text}
          rows={3}
          onChange={(e) => onChange(e.target.value)}
          className="rounded-control bg-tile2 px-2 py-1 text-sm text-fg outline-none"
        />
      </label>
    );
  }

  return (
    <label className="flex flex-col gap-1 text-xs text-fg3">
      {field.label}
      <input
        value={text}
        inputMode={field.type === 'number' ? 'numeric' : 'text'}
        onChange={(e) => onChange(e.target.value)}
        className="h-8 rounded-control bg-tile2 px-2 text-sm text-fg outline-none"
      />
    </label>
  );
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

function renderCell(v: unknown): string {
  if (v === null || v === undefined) return '—';
  if (typeof v === 'boolean') return v ? '是' : '否';
  return String(v);
}
