import { useCallback, useEffect, useMemo, useState } from 'react';
import { LoginPage } from '@/features/auth/LoginPage';
import { PhonePreview, type PreviewVod } from './PhonePreview';
import { ApiError, AuthError, api } from '@/lib/api';

type Kind = 'banners' | 'blocks' | 'links';
type Row = Record<string, string | number | number[]>;

type Field = {
  key: string;
  label: string;
  type?: 'text' | 'number' | 'select';
  options?: { value: string; label: string }[];
};

const STATUS_FIELD: Field = {
  key: 'status',
  label: '状态',
  type: 'select',
  options: [
    { value: 'published', label: '已发布' },
    { value: 'draft', label: '草稿' },
    { value: 'offline', label: '已下线' },
  ],
};

/** 三类内容的表单字段：与后端 DTO 同名，避免中间再映射一层。 */
const FIELDS: Record<Kind, Field[]> = {
  banners: [
    { key: 'title', label: '标题' },
    { key: 'subtitle', label: '副标题' },
    { key: 'pic', label: '图片地址' },
    { key: 'vod_id', label: '跳转影片 id', type: 'number' },
    { key: 'url', label: '跳转链接' },
    { key: 'sort', label: '排序', type: 'number' },
    STATUS_FIELD,
  ],
  blocks: [
    { key: 'title', label: '标题' },
    { key: 'subtitle', label: '副标题' },
    { key: 'layout', label: '布局（row/grid）' },
    {
      key: 'slot',
      label: '位置',
      type: 'select',
      options: [
        { value: 'home', label: '首页专区' },
        { value: 'featured', label: '编辑精选' },
        { value: 'hot', label: '热度榜' },
        { value: 'guess', label: '猜你喜欢' },
      ],
    },
    { key: 'sort', label: '排序', type: 'number' },
    STATUS_FIELD,
    { key: 'vod_ids', label: '影片 id（逗号分隔，按顺序展示）' },
  ],
  links: [
    { key: 'title', label: '标题' },
    { key: 'subtitle', label: '副标题' },
    { key: 'bg', label: '背景图' },
    {
      key: 'target_type',
      label: '目标类型',
      type: 'select',
      options: [
        { value: 'url', label: '链接' },
        { value: 'vod', label: '影片' },
        { value: 'topic', label: '专题' },
        { value: 'live', label: '直播' },
      ],
    },
    { key: 'target_id', label: '目标 id', type: 'number' },
    { key: 'url', label: '链接地址' },
    { key: 'sort', label: '排序', type: 'number' },
    STATUS_FIELD,
  ],
};

const TABS: { kind: Kind; label: string; endpoint: string }[] = [
  { kind: 'banners', label: '轮播', endpoint: 'home/banners' },
  { kind: 'blocks', label: '专区', endpoint: 'home/blocks' },
  { kind: 'links', label: '入口', endpoint: 'home/links' },
];

const EMPTY: Record<Kind, Row> = {
  banners: { id: 0, title: '', pic: '', vod_id: 0, sort: 0, status: 'published' },
  blocks: { id: 0, title: '', layout: 'row', slot: 'home', sort: 0, status: 'published', vod_ids: '' },
  links: { id: 0, title: '', target_type: 'url', target_id: 0, url: '', sort: 0, status: 'published' },
};

/** 首页编排：左边改，右边手机预览实时跟着变。 */
export function ComposePage() {
  const [authed, setAuthed] = useState(true);
  const [kind, setKind] = useState<Kind>('banners');
  const [rows, setRows] = useState<Record<Kind, Row[]>>({ banners: [], blocks: [], links: [] });
  const [form, setForm] = useState<Row>(EMPTY.banners);
  const [dockIcons, setDockIcons] = useState(true);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const endpointOf = (k: Kind) => TABS.find((t) => t.kind === k)!.endpoint;

  const load = useCallback(async () => {
    try {
      const [banners, blocks, links] = await Promise.all([
        api.get<{ list: Row[] }>('home/banners'),
        api.get<{ list: Row[] }>('home/blocks'),
        api.get<{ list: Row[] }>('home/links'),
      ]);
      setRows({ banners: banners.list ?? [], blocks: blocks.list ?? [], links: links.list ?? [] });
      setAuthed(true);
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const preview = usePreviewVods(rows);
  const blocksOf = (slot: string) => rows.blocks.filter((b) => b.slot === slot);

  async function save() {
    setBusy(true);
    setError('');
    try {
      await api.post(endpointOf(kind), normalize(kind, form));
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    setBusy(true);
    try {
      await api.del(`${endpointOf(kind)}/${id}`);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '删除失败');
    } finally {
      setBusy(false);
    }
  }

  if (!authed) return <LoginPage onSuccess={() => void load()} />;

  return (
    <div className="bento">
      {/* 左：列表 + 编辑 */}
      <section className="flex min-h-0 flex-col gap-3 lg:col-span-7">
        <div className="flex items-center gap-2">
          {TABS.map((t) => (
            <button
              key={t.kind}
              type="button"
              onClick={() => {
                setKind(t.kind);
                setForm(EMPTY[t.kind]);
              }}
              className={`h-7 rounded-pill px-3 text-sm font-bold ${
                kind === t.kind ? 'bg-lime text-ink' : 'bg-tile text-fg2 hover:bg-tile2'
              }`}
            >
              {t.label}
            </button>
          ))}
          <span className="flex-1" />
          <button
            type="button"
            onClick={() => setForm(EMPTY[kind])}
            className="h-7 rounded-pill bg-tile px-3 text-sm font-bold text-fg2 hover:bg-tile2"
          >
            新增
          </button>
        </div>

        <div className="grid min-h-0 flex-1 grid-cols-1 gap-3 xl:grid-cols-2">
          <ul className="flex min-h-0 flex-col gap-1 overflow-y-auto rounded-tile bg-tile p-2">
            {rows[kind].length === 0 ? (
              <li className="p-2 text-sm text-fg3">还没有内容</li>
            ) : null}
            {rows[kind].map((row) => (
              <li key={String(row.id)}>
                <div className="flex items-center gap-2 rounded-control px-2 py-1.5 hover:bg-tile2">
                  <button
                    type="button"
                    onClick={() => setForm(row)}
                    className="min-w-0 flex-1 truncate text-left text-sm"
                  >
                    <b className="font-semibold">{String(row.title || '未命名')}</b>
                    <span className="ml-2 font-mono text-xs text-fg3">
                      {String(row.slot ?? row.status ?? '')}
                    </span>
                  </button>
                  <button
                    type="button"
                    onClick={() => void remove(Number(row.id))}
                    className="shrink-0 rounded-chip px-2 py-0.5 text-xs text-tomato hover:bg-tomato hover:text-ink"
                  >
                    删除
                  </button>
                </div>
              </li>
            ))}
          </ul>

          <div className="flex min-h-0 flex-col gap-2 overflow-y-auto rounded-tile bg-tile p-3">
            {FIELDS[kind].map((f) => (
              <label key={f.key} className="flex flex-col gap-1 text-xs text-fg3">
                {f.label}
                {f.type === 'select' ? (
                  <select
                    value={String(form[f.key] ?? '')}
                    onChange={(e) => setForm({ ...form, [f.key]: e.target.value })}
                    className="h-8 rounded-control bg-tile2 px-2 text-sm text-fg outline-none"
                  >
                    {f.options?.map((o) => (
                      <option key={o.value} value={o.value}>
                        {o.label}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    value={String(form[f.key] ?? '')}
                    onChange={(e) => setForm({ ...form, [f.key]: e.target.value })}
                    inputMode={f.type === 'number' ? 'numeric' : 'text'}
                    className="h-8 rounded-control bg-tile2 px-2 text-sm text-fg outline-none"
                  />
                )}
              </label>
            ))}

            {error ? <p className="rounded-chip bg-tomato px-2 py-1 text-xs text-ink">{error}</p> : null}

            <button
              type="button"
              onClick={() => void save()}
              disabled={busy}
              className="mt-1 h-8 rounded-pill bg-lime text-sm font-bold text-ink disabled:opacity-40"
            >
              {form.id ? '保存修改' : '创建'}
            </button>
          </div>
        </div>
      </section>

      {/* 右：手机预览 */}
      <section className="flex min-h-0 flex-col gap-2 lg:col-span-5">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-fg2">客户端预览</h2>
          <label className="flex items-center gap-2 text-xs text-fg3">
            <input
              type="checkbox"
              checked={dockIcons}
              onChange={(e) => setDockIcons(e.target.checked)}
              className="h-3 w-3 accent-lime"
            />
            dock 图标
          </label>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto rounded-tile bg-tile p-3">
          <PhonePreview
            dockIcons={dockIcons}
            banners={rows.banners
              .filter((b) => b.status === 'published')
              .map((b) => ({ id: Number(b.id), title: String(b.title ?? ''), pic: String(b.pic ?? '') }))}
            hot={preview(blocksOf('hot'))}
            guess={preview(blocksOf('guess'))}
            links={rows.links.map((l) => ({ title: String(l.title ?? '') }))}
          />
        </div>
      </section>
    </div>
  );
}

/** 把表单里的字符串按字段类型转成后端要的类型。 */
function normalize(kind: Kind, form: Row): Row {
  const out: Row = { ...form, id: Number(form.id ?? 0) };
  for (const f of FIELDS[kind]) {
    if (f.type === 'number') out[f.key] = Number(form[f.key] ?? 0) || 0;
  }
  if (kind === 'blocks') {
    out.vod_ids = String(form.vod_ids ?? '')
      .split(',')
      .map((s) => Number(s.trim()))
      .filter((n) => Number.isInteger(n) && n > 0);
  }
  return out;
}

/**
 * 预览用：把专区的 vod_ids 换成真实影片（名称 + 封面）。
 *
 * 走 /admin/api/vods?ids=… 一次取回，避免逐条请求。
 */
function usePreviewVods(rows: Record<Kind, Row[]>) {
  const [cache, setCache] = useState<Record<number, PreviewVod>>({});
  const ids = useMemo(() => {
    const all = rows.blocks.flatMap((b) => (Array.isArray(b.vod_ids) ? b.vod_ids : []));
    return [...new Set(all.map(Number))].slice(0, 40);
  }, [rows.blocks]);

  useEffect(() => {
    if (ids.length === 0) return;
    const missing = ids.filter((id) => !cache[id]);
    if (missing.length === 0) return;
    void api
      .get<{ list: { vod_id: number; vod_name: string; vod_pic?: string }[] }>(
        `vods?ids=${missing.join(',')}&limit=50`,
      )
      .then((res) => {
        const next = { ...cache };
        for (const v of res.list ?? []) {
          next[v.vod_id] = { id: v.vod_id, name: v.vod_name, pic: v.vod_pic };
        }
        setCache(next);
      })
      .catch(() => undefined);
  }, [ids, cache]);

  return useCallback(
    (blocks: Row[]): PreviewVod[] => {
      const first = blocks
        .filter((b) => b.status === 'published')
        .sort((a, b) => Number(a.sort ?? 0) - Number(b.sort ?? 0))[0];
      const list = Array.isArray(first?.vod_ids) ? (first!.vod_ids as number[]) : [];
      return list.map((id) => cache[Number(id)] ?? { id: Number(id), name: `#${id}` });
    },
    [cache],
  );
}
