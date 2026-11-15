import { useCallback, useEffect, useState } from 'react';
import { LoginPage } from '@/features/auth/LoginPage';
import { DataTable } from '@/components/ui/DataTable';
import { FieldControl } from '@/components/ui/FieldControl';
import { ApiError, AuthError, api } from '@/lib/api';
import { RESOURCES, type ResourceConfig } from './schema';

type Row = Record<string, unknown>;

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
    try {
      await api.post(cfg.endpoint, toBody(cfg, form));
      setForm({});
      await load();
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

  async function openDetail(id: string) {
    if (!cfg.detailPath) return;
    try {
      setDetail(await api.get<Record<string, unknown>>(`${cfg.detailPath}?id=${id}`));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '详情加载失败');
    }
  }

  if (!authed) return <LoginPage onSuccess={() => void load()} reason="会话已失效，请重新登录" />;

  const pageCount = Math.max(1, Math.ceil(total / pageSize));

  return (
    <div className={`workbench${editable ? ' with-side' : ''}`}>
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">{cfg.title}</h2>
          <span className="badge">{total}</span>
          {error ? <span className="text-xs text-tomato">{error}</span> : null}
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
            rows={rows}
            loading={loading}
            columns={cfg.columns.map((c) => ({
              key: c.key,
              label: c.label,
              numeric: isNumericColumn(c.key),
              strong: isStrongColumn(c.key),
            }))}
            actions={(row) => (
              <>
                {cfg.detailPath ? (
                  <button
                    type="button"
                    className="rounded-chip px-2 py-1 text-xs text-fg2 hover:bg-tile2"
                    onClick={() => void openDetail(String(row[cfg.idKey]))}
                  >
                    详情
                  </button>
                ) : null}
                {editable ? (
                  <>
                      <button
                        type="button"
                        className="ml-1 rounded-chip px-2 py-1 text-xs text-fg2 hover:bg-tile2"
                        onClick={() => setForm(row)}
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        className="btn-danger ml-1 rounded-chip px-2 py-1 text-xs"
                        onClick={() => void remove(row[cfg.idKey])}
                      >
                        删除
                      </button>
                  </>
                ) : null}
              </>
            )}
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
