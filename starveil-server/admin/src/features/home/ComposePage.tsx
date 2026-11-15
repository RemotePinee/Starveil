import { useCallback, useEffect, useMemo, useState } from 'react';
import { FieldControl } from '@/components/ui/FieldControl';
import { PhonePreview, type PreviewVod } from './PhonePreview';
import { ApiError, AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';
import type { Field } from '@/features/resources/schema';

type Kind = 'banners' | 'blocks' | 'links';
type Row = Record<string, unknown>;
type TabKind = Kind | 'module';

/** 与插件后台 HomePage 的 7 个页签一一对应。 */
type Tab = { key: string; kind: TabKind; label: string; endpoint: string; slot?: string };

const TABS: Tab[] = [
  { key: 'banner', kind: 'banners', label: '轮播', endpoint: 'home/banners' },
  { key: 'featured', kind: 'blocks', label: '编辑精选', endpoint: 'home/blocks', slot: 'featured' },
  { key: 'hot', kind: 'blocks', label: '热度榜', endpoint: 'home/blocks', slot: 'hot' },
  { key: 'guess', kind: 'blocks', label: '猜你喜欢', endpoint: 'home/blocks', slot: 'guess' },
  { key: 'blocks', kind: 'blocks', label: '首页专区', endpoint: 'home/blocks', slot: 'home' },
  { key: 'links', kind: 'links', label: '快捷入口', endpoint: 'home/links' },
  { key: 'module', kind: 'module', label: '模块与底部菜单', endpoint: 'settings' },
];

const STATUS: Field = {
  key: 'status',
  label: '状态',
  type: 'select',
  options: [
    { value: 'published', label: '已发布' },
    { value: 'draft', label: '草稿' },
    { value: 'offline', label: '已下线' },
  ],
};

/** 三类内容的字段：与后端 DTO 同名。卡片位（精选/热榜/猜你喜欢）与专区共用 blocks 字段。 */
const FIELDS: Record<Kind, Field[]> = {
  banners: [
    { key: 'title', label: '标题（留空自动用影片名）' },
    { key: 'subtitle', label: '副标题' },
    { key: 'pic', label: '图片地址' },
    { key: 'vod_id', label: '跳转影片 id', type: 'number' },
    { key: 'url', label: '跳转链接' },
    { key: 'sort', label: '排序', type: 'number' },
    STATUS,
  ],
  blocks: [
    { key: 'title', label: '标题' },
    { key: 'subtitle', label: '副标题' },
    { key: 'layout', label: '布局（row / grid）' },
    { key: 'category_id', label: '分类 id（0=全部）', type: 'number' },
    { key: 'sort', label: '排序', type: 'number' },
    STATUS,
    { key: 'vod_ids', label: '影片 id（逗号分隔，按顺序显示）' },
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
    STATUS,
  ],
};

const EMPTY: Record<Kind, Row> = {
  banners: { id: 0, title: '', pic: '', vod_id: 0, sort: 0, status: 'published' },
  blocks: { id: 0, title: '', layout: 'row', category_id: 0, sort: 0, status: 'published', vod_ids: '' },
  links: { id: 0, title: '', target_type: 'url', target_id: 0, url: '', sort: 0, status: 'published' },
};

/** 模块页的字段（写 setting 表，整段 JSON）。 */
const MODULE_FIELDS: Field[] = [
  { key: 'home_modules', label: '首页模块顺序（JSON 数组）', type: 'textarea' },
  { key: 'bottom_tabs', label: '底部菜单（JSON 数组）', type: 'textarea' },
  { key: 'bottom_tab_icons', label: 'dock 显示图标', type: 'switch' },
];

/** 首页编排：7 个页签 + 左列表 / 中编辑 / 右预览。 */
export function ComposePage() {
  const [authed, setAuthed] = useState(true);
  const [tabKey, setTabKey] = useState('banner');
  const [rows, setRows] = useState<Record<Kind, Row[]>>({ banners: [], blocks: [], links: [] });
  const [form, setForm] = useState<Row>(EMPTY.banners);
  const [module, setModule] = useState<Row>({});
  const [moduleOrder, setModuleOrder] = useState<string[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const tab: Tab = TABS.find((t) => t.key === tabKey) ?? TABS[0]!;
  const kind: Kind = tab.kind === 'module' ? 'blocks' : tab.kind;

  const load = useCallback(async () => {
    try {
      const [banners, blocks, links, settings] = await Promise.all([
        api.get<{ list: Row[] }>('home/banners'),
        api.get<{ list: Row[] }>('home/blocks'),
        api.get<{ list: Row[] }>('home/links'),
        api.get<{ list: { key: string; value: string }[] }>('settings'),
      ]);
      setRows({ banners: banners.list ?? [], blocks: blocks.list ?? [], links: links.list ?? [] });
      const map: Row = {};
      for (const s of settings.list ?? []) map[s.key] = s.value;
      setModule({
        home_modules: map.home_modules ?? '[]',
        bottom_tabs: map.bottom_tabs ?? '[]',
        bottom_tab_icons: map.bottom_tab_icons === '1',
      });
      setModuleOrder(parseModules(map.home_modules));
      setAuthed(true);
      setError('');
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const visible = useMemo(() => {
    if (tab.kind === 'banners') return rows.banners;
    if (tab.kind === 'blocks') return rows.blocks.filter((b) => b.slot === tab.slot);
    if (tab.kind === 'links') return rows.links;
    return [];
  }, [rows, tab]);

  const preview = usePreviewVods(rows);
  const blocksOf = (slot: string) =>
    rows.blocks.filter((b) => b.slot === slot && b.status === 'published');

  // 首页专区（slot=home）逐块渲染，与客户端 HomeBlockSection 对应
  const previewBlocks = blocksOf('home').map((b) => ({
    id: Number(b.id),
    title: String(b.title ?? ''),
    layout: String(b.layout ?? 'row'),
    vods: preview([b]),
  }));

  function switchTab(next: Tab) {
    setTabKey(next.key);
    setError('');
    setForm(next.kind === 'module' || next.kind === undefined ? {} : EMPTY[next.kind]);
  }

  async function save() {
    setBusy(true);
    setError('');
    try {
      if (tab.kind === 'module') {
        await api.put('settings', {
          items: {
            home_modules: String(module.home_modules ?? '[]'),
            bottom_tabs: String(module.bottom_tabs ?? '[]'),
            bottom_tab_icons: module.bottom_tab_icons ? '1' : '0',
          },
        });
      } else {
        await api.post(tab.endpoint, normalize(tab.kind, form, tab.slot));
        setForm(EMPTY[tab.kind]);
      }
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
      await api.del(`${tab.endpoint}/${String(id)}`);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '删除失败');
    } finally {
      setBusy(false);
    }
  }

  useAuthGuard(authed);

  return (
    <div className="workbench with-list-side">
      {/* 左：页签 + 列表 */}
      <section className="pane">
        <div className="pane-head flex-wrap gap-1">
          {TABS.map((t) => (
            <button
              key={t.key}
              type="button"
              aria-pressed={tabKey === t.key}
              onClick={() => switchTab(t)}
              className={`rounded-pill px-2.5 py-1 text-mini font-semibold transition-colors ${
                tabKey === t.key ? 'bg-lime text-ink' : 'text-fg3 hover:bg-tile2 hover:text-fg2'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
        <div className="px-4 pt-3">
          <div className="flex items-center gap-1.5 font-mono text-micro uppercase tracking-[0.2em] text-fg3">
            <span className="h-1 w-1 rounded-pill bg-current" />
            {tab.label}
            <span className="ml-auto">{visible.length}</span>
          </div>
        </div>
        <div className="pane-body">
          {tab.kind === 'module' ? (
            <p className="p-4 text-sm text-fg3">
              模块顺序与底部菜单在右侧编辑，改动即时作用到客户端预览。
            </p>
          ) : (
            <ul className="flex flex-col gap-0.5 p-2">
              {visible.length === 0 ? <li className="empty">这个位置还没有内容</li> : null}
              {visible.map((row) => (
                <li key={String(row.id)}>
                  <div
                    className={`group flex items-center gap-2 rounded-control px-2.5 py-2 transition-colors hover:bg-tile2 ${
                      String(form.id) === String(row.id) ? 'bg-tile2' : ''
                    }`}
                  >
                    <button type="button" onClick={() => setForm(row)} className="min-w-0 flex-1 text-left">
                      <div className="truncate text-sm font-semibold tracking-tight text-fg">
                        {String(row.title || '未命名')}
                      </div>
                      <div className="mt-0.5 truncate font-mono text-micro uppercase tracking-[0.14em] text-fg3">
                        {String(row.status ?? 'draft')} · sort {String(row.sort ?? 0)}
                      </div>
                    </button>
                    <button
                      type="button"
                      aria-label={`删除 ${String(row.title ?? '')}`}
                      onClick={() => void remove(row.id)}
                      className="row-act row-act-danger shrink-0 opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
                    >
                      删除
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
        <div className="pane-foot">
          {tab.kind !== 'module' ? (
            <button type="button" className="btn btn-ghost" onClick={() => setForm(EMPTY[kind])}>
              新建{tab.label}
            </button>
          ) : null}
        </div>
      </section>

      {/* 中：编辑 */}
      <section className="pane">
        <div className="pane-head">
          <div className="flex flex-col gap-1.5">
            <span className="font-mono text-micro uppercase tracking-[0.2em] text-fg3">
              {form.id ? 'EDIT' : 'CREATE'}
            </span>
            <h2 className="text-base font-bold tracking-tight text-fg">
              {tab.kind === 'module' ? tab.label : `${tab.label} · ${form.title ? String(form.title) : '未命名'}`}
            </h2>
          </div>
          {error ? <span className="ml-auto text-xs text-tomato">{error}</span> : null}
        </div>
        <div className="pane-body">
          <div className="flex flex-col gap-3 p-4">
            {tab.kind === 'module'
              ? MODULE_FIELDS.map((f) => (
                  <FieldControl
                    key={f.key}
                    field={f}
                    value={module[f.key]}
                    onChange={(v) => setModule((prev) => ({ ...prev, [f.key]: v }))}
                  />
                ))
              : FIELDS[kind].map((f) => (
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
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => (tab.kind === 'module' ? void load() : setForm(EMPTY[kind]))}
          >
            {tab.kind === 'module' ? '重置' : '清空'}
          </button>
          <span className="flex-1" />
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
            {busy ? '保存中…' : '保存'}
          </button>
        </div>
      </section>

      {/* 右：客户端预览 */}
      <section className="pane">
        <div className="pane-head">
          <div className="flex flex-col gap-1.5">
            <span className="font-mono text-micro uppercase tracking-[0.2em] text-fg3">Preview</span>
            <h2 className="text-base font-bold tracking-tight text-fg">客户端预览</h2>
          </div>
          <span className="flex-1" />
          <label className="flex items-center gap-2 text-xs text-fg3">
            <input
              type="checkbox"
              checked={Boolean(module.bottom_tab_icons)}
              onChange={(e) => setModule((prev) => ({ ...prev, bottom_tab_icons: e.target.checked }))}
              className="h-3 w-3 accent-lime"
            />
            dock 图标
          </label>
        </div>
        <div className="pane-body flex justify-center overflow-hidden p-3">
          <PhonePreview
            dockIcons={Boolean(module.bottom_tab_icons)}
            modules={moduleOrder}
            banners={rows.banners
              .filter((b) => b.status === 'published')
              .map((b) => ({ id: Number(b.id), title: String(b.title ?? ''), pic: String(b.pic ?? '') }))}
            links={rows.links.map((l) => ({ title: String(l.title ?? '') }))}
            featured={preview(blocksOf('featured'))}
            blocks={previewBlocks}
            hot={preview(blocksOf('hot'))}
            guess={preview(blocksOf('guess'))}
          />
        </div>
      </section>
    </div>
  );
}

/** 表单值按字段类型转换；卡片位保存时强制带上自己的 slot。 */
function normalize(kind: Kind, form: Row, slot?: string): Row {
  const out: Row = { ...form, id: Number(form.id ?? 0) };
  for (const f of FIELDS[kind]) {
    if (f.type === 'number') out[f.key] = Number(form[f.key] ?? 0) || 0;
  }
  if (kind === 'blocks') {
    out.slot = slot ?? form.slot ?? 'home';
    out.vod_ids = String(form.vod_ids ?? '')
      .split(',')
      .map((s) => Number(s.trim()))
      .filter((n) => Number.isInteger(n) && n > 0);
  }
  return out;
}

/** 预览用：把专区 vod_ids 换成真实影片（一次批量取回）。 */
function usePreviewVods(rows: Record<Kind, Row[]>) {
  const [cache, setCache] = useState<Record<number, PreviewVod>>({});
  const ids = useMemo(() => {
    const all = rows.blocks.flatMap((b) => (Array.isArray(b.vod_ids) ? b.vod_ids : []));
    return [...new Set(all.map(Number))].slice(0, 40);
  }, [rows.blocks]);

  useEffect(() => {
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
      const first = [...blocks].sort((a, b) => Number(a.sort ?? 0) - Number(b.sort ?? 0))[0];
      const list = Array.isArray(first?.vod_ids) ? (first.vod_ids as number[]) : [];
      return list.map((id) => cache[Number(id)] ?? { id: Number(id), name: `#${id}` });
    },
    [cache],
  );
}

/** parseModules 解析后台 home_modules（JSON 数组），失败返回空数组走默认顺序。 */
function parseModules(raw: unknown): string[] {
  try {
    const v = JSON.parse(String(raw ?? '[]'));
    return Array.isArray(v) ? v.map((x) => String(x)) : [];
  } catch {
    return [];
  }
}
