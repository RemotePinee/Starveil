/**
 * 首页编排：左（模块开关/顺序 + 底栏配置）/ 中（客户端预览）/ 右（片库选片）。
 *
 * 数据契约（与客户端 + 插件一致）：
 * - `home_modules`：首页模块顺序，勾掉即从数组里去掉；
 * - `bottom_tabs`：`{id,label,icon,visible,order,mode}`，最多 5 个可见；
 * - `bottom_tab_icons`：底栏是否画图标，关掉后客户端只画文字、字号放大一档。
 * 这三个都是 setting 里的 JSON，保存即生效。
 */
import { useCallback, useEffect, useMemo, useState } from 'react';
import { ApiError, AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';
import { Select } from '@/components/ui/Select';
import { Toast } from '@/components/ui/Toast';
import { MODULE_LABELS, PhonePreview, type PreviewDock, type PreviewVod } from './PhonePreview';
import { TAB_ICON_LABELS, TabIcon } from './TabIcon';

type Row = Record<string, unknown>;
type Module = { key: string; on: boolean };
type DockTab = { id: string; label: string; icon: string; mode: string; visible: boolean };

const ALL_MODULES = Object.keys(MODULE_LABELS);
const DEFAULT_DOCK: DockTab[] = [
  { id: 'home', label: '首页', icon: 'home', mode: 'home', visible: true },
  { id: 'second', label: '短剧', icon: 'shortplay', mode: 'shortplay', visible: true },
  { id: 'rank', label: '榜单', icon: 'rank', mode: 'rank', visible: true },
  { id: 'member', label: '会员', icon: 'vip', mode: 'vip', visible: true },
  { id: 'mine', label: '我的', icon: 'user', mode: 'user', visible: true },
];
const ICONS = Object.keys(TAB_ICON_LABELS);
/** 客户端只认这 5 个栏位 id：增删都在这 5 个里取，最多 5 栏。 */
const TAB_IDS = ['home', 'second', 'rank', 'member', 'mine'];
const TAB_ID_LABELS: Record<string, string> = {
  home: '首页',
  second: '第二栏',
  rank: '榜单',
  member: '会员',
  mine: '我的',
};
const MODES = ['home', 'topic', 'live', 'shortplay', 'rank', 'vip', 'user'];
const MODE_LABELS: Record<string, string> = {
  home: '首页',
  topic: '专题列表',
  live: '直播',
  shortplay: '短剧',
  rank: '榜单',
  vip: '会员中心',
  user: '个人中心',
};

export function ComposePage() {
  const [authed, setAuthed] = useState(true);
  const [modules, setModules] = useState<Module[]>([]);
  const [dock, setDock] = useState<DockTab[]>(DEFAULT_DOCK);
  const [dockIcons, setDockIcons] = useState(true);
  // 会员体系关掉后：底栏会员行整行锁定（图标/去向/名称钉住），预览里也不再出现
  const [memberOff, setMemberOff] = useState(false);
  const [rows, setRows] = useState<{ banners: Row[]; blocks: Row[]; links: Row[] }>({
    banners: [],
    blocks: [],
    links: [],
  });
  const [current, setCurrent] = useState('hot');
  const [keyword, setKeyword] = useState('');
  const [results, setResults] = useState<PreviewVod[]>([]);
  const [notice, setNotice] = useState('');
  // 底栏哪一行处于展开编辑状态；默认全收起，列表才干净
  const [openDock, setOpenDock] = useState<string | null>(null);
  // 拖拽排序：dragFrom 是被拖的行，dragOver 是当前悬停的目标行
  const [dragFrom, setDragFrom] = useState<number | null>(null);
  const [dragOver, setDragOver] = useState<number | null>(null);
  const [error, setError] = useState('');

  useAuthGuard(authed);

  const load = useCallback(async () => {
    try {
      const [settings, banners, blocks, links] = await Promise.all([
        api.get<{ list: { key: string; value: string }[] }>('settings'),
        api.get<{ list: Row[] }>('home/banners'),
        api.get<{ list: Row[] }>('home/blocks'),
        api.get<{ list: Row[] }>('home/links'),
      ]);
      const map: Record<string, string> = {};
      for (const s of settings.list ?? []) map[s.key] = s.value;

      // 后台没配过（空数组/缺失）时按客户端默认全开，否则整页都是 OFF，像坏了一样
      const saved = parseList(map.home_modules);
      const enabled = saved.length > 0 ? saved : ALL_MODULES;
      const ordered = [
        ...enabled.filter((k) => ALL_MODULES.includes(k)),
        ...ALL_MODULES.filter((k) => !enabled.includes(k)),
      ];
      setModules(ordered.map((k) => ({ key: k, on: enabled.includes(k) })));
      setDock(parseDock(map.bottom_tabs));
      setDockIcons(map.bottom_tab_icons !== '0');
      setMemberOff(map.member_enabled === '0');
      setRows({ banners: banners.list ?? [], blocks: blocks.list ?? [], links: links.list ?? [] });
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

  const preview = usePreviewVods(rows);
  const blocksOf = (slot: string) => rows.blocks.filter((b) => b.slot === slot && b.status === 'published');

  /** group 取某个位置的专区，标题用后台配的 title（留空回落到默认文案）。 */
  const group = (slot: string, fallback: string) => {
    const block = blocksOf(slot)[0];
    return { title: String(block?.title ?? '') || fallback, vods: block ? preview([block]) : [] };
  };

  /**
   * save 保存三项配置。
   *
   * 底栏规则对齐插件 HomePage::tabsAction / syncMembershipTabs：
   * - 会员体系关闭时，会员行整行锁定并强制不显示，不占 5 个名额；
   * - 会员体系开着时，可见栏位最多 5 个，超了就把排在最后的非会员栏挤掉，
   *   并明确提示被挤掉的是哪一栏（静默丢弃会让人以为保存没生效）。
   */
  async function save(next: { modules?: Module[]; dock?: DockTab[]; icons?: boolean }) {
    const m = next.modules ?? modules;
    const ic = next.icons ?? dockIcons;
    const locked = memberOff ? ['member'] : [];

    let d = (next.dock ?? dock).map((t) =>
      locked.includes(t.id) ? { ...t, visible: false, icon: 'vip', mode: 'vip' } : t,
    );

    if (!memberOff) {
      const member = d.find((t) => t.id === 'member');
      if (member) d = d.map((t) => (t.id === 'member' ? { ...t, visible: true } : t));
      // 会员必须显示，其余按顺序取到 5 个为止
      let kept = 0;
      const dropped: string[] = [];
      d = d.map((t) => {
        if (!t.visible) return t;
        kept += 1;
        if (kept <= 5) return t;
        dropped.push(t.label);
        return { ...t, visible: false };
      });
      if (dropped.length > 0) setNotice(`会员入口已恢复，挤掉了「${dropped[0]}」`);
    }

    const payload = {
      home_modules: JSON.stringify(m.filter((x) => x.on).map((x) => x.key)),
      bottom_tabs: JSON.stringify(
        d.map((t, i) => ({
          id: t.id,
          label: t.label,
          icon: t.icon,
          mode: t.mode,
          visible: t.visible,
          order: i,
        })),
      ),
      bottom_tab_icons: ic ? '1' : '0',
    };
    setModules(m);
    setDock(d);
    setDockIcons(ic);
    try {
      await api.put('settings', { items: payload });
      if (!notice) setNotice('已保存');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '保存失败');
    }
  }

  const toggleModule = (key: string) => {
    void save({ modules: modules.map((m) => (m.key === key ? { ...m, on: !m.on } : m)) });
  };

  /** reorder 把 from 位置的行插到 to 位置（拖拽排序用）。 */
  const reorder = (from: number, to: number) => {
    const next = [...modules];
    const [row] = next.splice(from, 1);
    if (!row) return;
    next.splice(to, 0, row);
    void save({ modules: next });
  };

  async function search() {
    setError('');
    const q = keyword.trim();
    const res = await api.get<{ list: { vod_id: number; vod_name: string; vod_pic?: string }[] }>(
      `vods?wd=${encodeURIComponent(q)}&limit=20`,
    );
    setResults((res.list ?? []).map((v) => ({ id: v.vod_id, name: v.vod_name, pic: v.vod_pic })));
  }

  /** 把片子加入当前模块：只对 featured / hot / guess / 专区（blocks）生效。 */
  /**
   * saveBlockTitle 保存某个位置的区块标题。
   *
   * 客户端读的是 `block.title`（留空回落到默认文案），所以改标题=改这一行；
   * 该位置还没有 block 时用最小字段新建一条，否则运营改完看不到效果。
   */
  async function saveBlockTitle(slot: string, title: string, subtitle: string) {
    const block = rows.blocks.find((b) => b.slot === slot);
    const body: Row = {
      id: Number(block?.id ?? 0),
      title,
      subtitle,
      layout: String(block?.layout ?? 'row'),
      slot,
      category_id: Number(block?.category_id ?? 0),
      sort: Number(block?.sort ?? 0),
      status: String(block?.status ?? 'published'),
      vod_ids: Array.isArray(block?.vod_ids) ? block.vod_ids : [],
    };
    await api.post('home/blocks', body);
    setNotice('标题已保存');
    await load();
  }

  async function addVod(vod: PreviewVod) {
    const slot = current === 'blocks' ? 'home' : current;
    const block = rows.blocks.find((b) => b.slot === slot) ?? rows.blocks[0];
    if (!block) {
      setError('该模块还没有对应的专区，请先在「专区」里新建');
      return;
    }
    const ids = Array.isArray(block.vod_ids) ? (block.vod_ids as number[]) : [];
    if (ids.includes(vod.id)) {
      setNotice('已在列表中');
      return;
    }
    await api.post('home/blocks', { ...block, vod_ids: [...ids, vod.id] });
    setNotice(`已把「${vod.name}」加入该模块`);
    await load();
  }

  /** removeVod 从当前模块里摘掉一部片，顺序保持其余不变。 */
  async function removeVod(vodID: number) {
    const slot = current === 'blocks' ? 'home' : current;
    const block = rows.blocks.find((b) => b.slot === slot);
    if (!block) return;
    const ids = (Array.isArray(block.vod_ids) ? (block.vod_ids as number[]) : []).filter(
      (id) => Number(id) !== vodID,
    );
    await api.post('home/blocks', { ...block, vod_ids: ids });
    setNotice('已移除，配置页同步更新');
    await load();
  }

  /** 当前模块已配置的影片（专区取第一个 home 区块）。 */
  const configuredVods: PreviewVod[] =
    current === 'banner' || current === 'links'
      ? []
      : preview(blocksOf(current === 'blocks' ? 'home' : current));

  const enabledModules = modules.filter((m) => m.on).map((m) => m.key);

  return (
    <div className="compose-page">
      {/* 左：模块与底栏 */}
      <section className="compose-list scroll-stable flex min-h-0 flex-col overflow-auto rounded-tile bg-tile px-2.5 py-3">
        <div className="flex items-baseline gap-2 px-2 pb-2">
          <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">首页模块</b>
          <em className="ml-auto font-mono text-kicker not-italic text-fg3">{enabledModules.length}</em>
        </div>

        <div className="flex flex-col gap-0.5">
          {modules.map((m, i) => (
            <div
              key={m.key}
              draggable
              onDragStart={(e) => {
                setDragFrom(i);
                e.dataTransfer.effectAllowed = 'move';
              }}
              onDragOver={(e) => {
                e.preventDefault();
                setDragOver(i);
              }}
              onDragEnd={() => {
                setDragFrom(null);
                setDragOver(null);
              }}
              onDrop={(e) => {
                e.preventDefault();
                if (dragFrom !== null && dragFrom !== i) reorder(dragFrom, i);
                setDragFrom(null);
                setDragOver(null);
              }}
              className={`group flex cursor-grab items-center gap-1.5 rounded-control px-1.5 py-1 transition-colors hover:bg-tile2 ${
                current === m.key ? 'bg-tile2' : ''
              } ${m.on ? '' : 'opacity-40'} ${dragOver === i ? 'bg-tile' : ''}`}
            >
              <span aria-hidden className="w-3 text-center text-kicker text-fg3">
                ⠿
              </span>
              <span className="w-3.5 font-mono text-kicker text-fg3">{String(i + 1).padStart(2, '0')}</span>
              <button type="button" onClick={() => setCurrent(m.key)} className="min-w-0 flex-1 text-left">
                <span className="truncate text-mini font-semibold text-fg">{MODULE_LABELS[m.key]}</span>
              </button>
              <button
                type="button"
                aria-label={m.on ? '隐藏该模块' : '显示该模块'}
                aria-pressed={m.on}
                onClick={() => toggleModule(m.key)}
                className={`h-3 w-3 shrink-0 rounded-pill ${m.on ? 'bg-lime' : 'bg-soft'}`}
              />
            </div>
          ))}
        </div>

        <div className="my-2 h-px bg-soft" />

        <div className="flex items-center gap-2 px-2 pb-1.5">
          <span className="text-mini font-semibold text-fg2">底栏图标</span>
          <span className="ml-auto text-kicker text-fg3">{dockIcons ? '显示' : '仅文字'}</span>
          <button
            type="button"
            role="switch"
            aria-checked={dockIcons}
            onClick={() => void save({ icons: !dockIcons })}
            className={`h-3.5 w-6 shrink-0 rounded-pill ${dockIcons ? 'bg-lime' : 'bg-tile2'}`}
          >
            <span
              className={`block h-2.5 w-2.5 rounded-pill bg-canvas transition-transform ${
                dockIcons ? 'translate-x-3' : 'translate-x-0.5'
              }`}
            />
          </button>
        </div>

        {/* 栏位标题行：左边说明，右边计数 + 一个安静的「+」，不再单独占一行按钮 */}
        <div className="flex items-center gap-2 px-2 pb-1">
          <span className="font-mono text-kicker uppercase tracking-[0.18em] text-fg3">Dock</span>
          <span className="ml-auto font-mono text-kicker text-fg3">
            {dock.filter((t) => !(memberOff && t.id === 'member')).length}/5
          </span>
          <button
            type="button"
            aria-label="增加栏位"
            disabled={dock.filter((t) => !(memberOff && t.id === 'member')).length >= 5}
            onClick={() => {
              const unused = TAB_IDS.find((id) => !dock.some((t) => t.id === id));
              if (!unused) return;
              void save({
                dock: [
                  ...dock,
                  {
                    id: unused,
                    label: TAB_ID_LABELS[unused] ?? '新栏位',
                    icon: unused === 'second' ? 'topic' : unused,
                    mode: unused === 'member' ? 'vip' : unused === 'mine' ? 'user' : unused,
                    visible: true,
                  },
                ],
              });
            }}
            className="grid h-5 w-5 shrink-0 place-items-center rounded-pill bg-tile2 text-mini text-fg2 transition-colors hover:bg-tile hover:text-fg disabled:opacity-30"
          >
            +
          </button>
        </div>

        <div className="flex flex-col gap-1 px-1">
          {dock.map((t, i) => {
            // 会员体系关闭时，会员行整行锁定（跟插件一样：改名称/图标/去向都不生效）
            const locked = memberOff && t.id === 'member';
            return (
            <div key={t.id} className={`rounded-control ${locked ? 'opacity-40' : ''}`}>
              <div
                className={`flex items-center gap-2 rounded-control px-1.5 py-1.5 transition-colors ${
                  locked ? '' : 'hover:bg-tile2'
                } ${openDock === t.id && !locked ? 'bg-tile2' : ''}`}
              >
                <span
                  className={`grid h-4 w-4 shrink-0 place-items-center rounded-tiny ${
                    t.visible && !locked ? 'bg-lime text-ink' : 'bg-tile2 text-fg3'
                  }`}
                >
                  <TabIcon icon={t.icon} className="h-3 w-3" />
                </span>
                <button
                  type="button"
                  disabled={locked}
                  onClick={() => setOpenDock(openDock === t.id ? null : t.id)}
                  className="flex min-w-0 flex-1 items-baseline gap-1.5 text-left"
                  aria-expanded={openDock === t.id}
                >
                  <span className="truncate text-mini font-semibold text-fg">{t.label}</span>
                  <span className="shrink-0 text-kicker text-fg3">
                    {locked ? '会员体系已关闭' : `→ ${MODE_LABELS[t.mode] ?? t.mode}`}
                  </span>
                </button>
                <button
                  type="button"
                  aria-label={t.visible ? '隐藏该栏' : '显示该栏'}
                  aria-pressed={t.visible && !locked}
                  disabled={locked}
                  onClick={() => {
                    const next = [...dock];
                    next[i] = { ...t, visible: !t.visible };
                    void save({ dock: next });
                  }}
                  className={`h-2.5 w-2.5 shrink-0 rounded-pill ${
                    t.visible && !locked ? 'bg-lime' : 'bg-soft'
                  }`}
                />
                <button
                  type="button"
                  aria-label={`删除 ${t.label}`}
                  disabled={locked || dock.length <= 1}
                  onClick={() => void save({ dock: dock.filter((_, idx) => idx !== i) })}
                  className="grid h-5 w-5 shrink-0 place-items-center rounded-full bg-tile2 text-mini text-fg3 hover:bg-tile3 hover:text-tomato disabled:opacity-30"
                >
                  ×
                </button>
              </div>

              {openDock === t.id && !locked ? (
                <div className="flex flex-col gap-1 px-1.5 pb-2 pt-1">
                  <label className="flex items-center gap-2 text-kicker text-fg3">
                    名称
                    <input
                      value={t.label}
                      onChange={(e) => {
                        const next = [...dock];
                        next[i] = { ...t, label: e.target.value };
                        setDock(next);
                      }}
                      onBlur={() => void save({})}
                      className="ctl h-6 flex-1 text-mini"
                      aria-label="按钮名称"
                    />
                  </label>
                  <div className="flex items-center gap-2 text-kicker text-fg3">
                    图标
                    <Select
                      className="flex-1"
                      compact
                      value={t.icon}
                      ariaLabel="图标"
                      options={ICONS.map((k) => ({
                        value: k,
                        label: TAB_ICON_LABELS[k as keyof typeof TAB_ICON_LABELS],
                      }))}
                      onChange={(v) => {
                        const next = [...dock];
                        next[i] = { ...t, icon: v };
                        void save({ dock: next });
                      }}
                    />
                  </div>
                  <div className="flex items-center gap-2 text-kicker text-fg3">
                    去向
                    <Select
                      className="flex-1"
                      compact
                      value={t.mode}
                      ariaLabel="去向"
                      options={MODES.map((k) => ({ value: k, label: MODE_LABELS[k] ?? k }))}
                      onChange={(v) => {
                        const next = [...dock];
                        next[i] = { ...t, mode: v };
                        void save({ dock: next });
                      }}
                    />
                  </div>
                </div>
              ) : null}
            </div>
            );
          })}
        </div>
      </section>

      {/* 中：客户端预览。直接坐在页面底上，靠投影分层，不要再套一大块背板 */}
      <section className="compose-preview min-h-0 py-2">
        <PhonePreview
          dockIcons={dockIcons}
          dockTabs={
            dock
              // 会员体系关闭时，客户端不画会员入口，预览也不该画（不然对不上真机）
              .filter((t) => !(memberOff && t.id === 'member'))
              .map((t) => ({ label: t.label, icon: t.icon, visible: t.visible })) as PreviewDock[]
          }
          modules={enabledModules}
          banners={rows.banners
            .filter((b) => b.status === 'published')
            .map((b) => ({ id: Number(b.id), title: String(b.title ?? ''), pic: String(b.pic ?? '') }))}
          links={rows.links.map((l) => ({ title: String(l.title ?? '') }))}
          featured={group('featured', '编辑精选')}
          blocks={blocksOf('home').map((b) => ({
            id: Number(b.id),
            title: String(b.title ?? ''),
            layout: String(b.layout ?? 'row'),
            vods: preview([b]),
          }))}
          hot={group('hot', '热度榜')}
          guess={group('guess', '猜你喜欢')}
          continueWatching={preview(blocksOf('continue'))}
        />
      </section>

      {/* 右：片库选片 */}
      <section className="compose-editor flex min-h-0 flex-col rounded-tile bg-tile p-3">
        <div className="px-0.5 pb-2 pt-2.5 font-mono text-kicker uppercase tracking-[0.14em] text-fg3">
          当前模块 · {MODULE_LABELS[current]}
        </div>

        <ModuleTitleField
          module={current}
          block={rows.blocks.find((b) => b.slot === (current === 'blocks' ? 'home' : current))}
          onSave={saveBlockTitle}
        />

        {/*
         * 已配置内容：读的是同一张 home_block / vod_ids，
         * 所以这里删一部，/home/featured、/home/hot 那些页面立刻同步（都读同一行）。
         */}
        <div className="flex flex-col gap-1 pb-2">
          <div className="flex items-baseline gap-2">
            <span className="text-mini font-semibold text-fg2">已配置</span>
            <span className="font-mono text-kicker text-fg3">{configuredVods.length}</span>
            <span className="ml-auto text-kicker text-fg3">删除即时同步到配置页</span>
          </div>
          {configuredVods.length === 0 ? (
            <p className="text-kicker text-fg3">这个模块还没有配置影片</p>
          ) : (
            <div className="flex max-h-40 flex-col gap-0.5 overflow-auto">
              {configuredVods.map((v, i) => (
                <div key={`${v.id}-${i}`} className="flex items-center gap-2 rounded-control px-1 py-1 hover:bg-tile2">
                  <span className="w-4 shrink-0 text-center font-mono text-kicker text-fg3">{i + 1}</span>
                  <span className="min-w-0 flex-1 truncate text-mini text-fg">{v.name}</span>
                  <span className="shrink-0 font-mono text-kicker text-fg3">#{v.id}</span>
                  <button
                    type="button"
                    aria-label={`移除 ${v.name}`}
                    onClick={() => void removeVod(v.id)}
                    className="row-act row-act-danger shrink-0 px-1"
                  >
                    ×
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="flex h-7 items-center gap-1.5 rounded-pill bg-tile2 px-2.5 text-mini text-fg3">
          <span aria-hidden>⌕</span>
          <input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void search();
            }}
            placeholder="搜片库，回车搜索"
            className="min-w-0 flex-1 bg-transparent text-fg outline-none"
          />
        </div>

        {error ? <p className="rounded-control bg-tomato px-2 py-1 text-kicker text-ink">{error}</p> : null}
        {notice ? <Toast text={notice} /> : null}
        <div className="mt-1 flex min-h-0 flex-1 flex-col gap-0.5 overflow-auto">
          {results.length === 0 ? <p className="empty">搜一下片名，回车</p> : null}
          {results.map((v) => (
            <div key={v.id} className="flex items-center gap-2 rounded-control px-1.5 py-1.5 hover:bg-tile2">
              <span
                className="h-8 w-6 shrink-0 rounded-tiny"
                style={{ background: `var(--sf-poster-${(v.id % 5) + 1})` }}
              />
              <div className="min-w-0 flex-1">
                <div className="truncate text-mini font-semibold text-fg">{v.name}</div>
                <div className="font-mono text-kicker text-fg3">#{v.id}</div>
              </div>
              <button type="button" className="row-act" onClick={() => void addVod(v)}>
                加入
              </button>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}

/** 解析 home_modules（JSON 数组），非法值回落空数组。 */
function parseList(raw?: string): string[] {
  try {
    const v = JSON.parse(raw ?? '[]');
    return Array.isArray(v) ? v.map(String) : [];
  } catch {
    return [];
  }
}

/** 解析 bottom_tabs；缺字段按默认 5 栏补齐。 */
function parseDock(raw?: string): DockTab[] {
  try {
    const v = JSON.parse(raw ?? '[]') as DockTab[];
    if (!Array.isArray(v) || v.length === 0) return DEFAULT_DOCK;
    return v
      .map((t) => ({
        id: String(t.id ?? ''),
        label: String(t.label ?? ''),
        icon: String(t.icon ?? 'topic'),
        mode: String(t.mode ?? 'topic'),
        visible: t.visible !== false,
      }))
      .slice(0, 5);
  } catch {
    return DEFAULT_DOCK;
  }
}

/** 把专区里的 vod_ids 换成真实影片（一次批量取回）。 */
function usePreviewVods(rows: { blocks: Row[] }) {
  const [cache, setCache] = useState<Record<number, PreviewVod>>({});
  const ids = useMemo(() => {
    const all = rows.blocks.flatMap((b) => (Array.isArray(b.vod_ids) ? (b.vod_ids as number[]) : []));
    return [...new Set(all.map(Number))].slice(0, 60);
  }, [rows.blocks]);

  useEffect(() => {
    const missing = ids.filter((id) => !cache[id]);
    if (missing.length === 0) return;
    void api
      .get<{ list: { vod_id: number; vod_name: string; vod_pic?: string }[] }>(
        `vods?ids=${missing.join(',')}&limit=60`,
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
    (list: Row[]): PreviewVod[] => {
      const first = list[0];
      const vodIDs = Array.isArray(first?.vod_ids) ? (first.vod_ids as number[]) : [];
      return vodIDs.map((id) => cache[Number(id)] ?? { id: Number(id), name: `#${id}` });
    },
    [cache],
  );
}

/**
 * ModuleTitleField：在「当前模块」里直接改区块标题。
 *
 * 客户端展示的标题来自 `block.title`（留空回落到内置文案），
 * 所以这里改完保存的是同一个字段；轮播 / 快捷入口 / 继续观看 / 专题 / 直播
 * 的标题是客户端写死的，只给出说明，不放输入框骗人。
 */
function ModuleTitleField({
  module,
  block,
  onSave,
}: {
  module: string;
  block?: Row;
  onSave: (slot: string, title: string, subtitle: string) => Promise<void>;
}) {
  const editable = ['featured', 'hot', 'guess', 'blocks'].includes(module);
  const slot = module === 'blocks' ? 'home' : module;
  const [title, setTitle] = useState('');
  const [subtitle, setSubtitle] = useState('');
  const [busy, setBusy] = useState(false);

  // 切模块时把该区块现有的标题填进来
  useEffect(() => {
    setTitle(String(block?.title ?? ''));
    setSubtitle(String(block?.subtitle ?? ''));
  }, [module, block?.id, block?.title, block?.subtitle]);

  if (!editable) {
    return (
      <p className="px-0.5 pb-2 text-kicker text-fg3">这个模块的标题由客户端固定，不在后台配置</p>
    );
  }

  return (
    <div className="flex flex-col gap-1.5 pb-2">
      {/* 标签列定宽 42px：标题/副标题字数不同也不会把输入框挤得左边缘不齐 */}
      <label className="grid grid-cols-[34px_1fr] items-center gap-1.5 text-kicker text-fg3">
        标题
        <input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="留空用默认文案"
          className="ctl h-7 w-full text-mini"
        />
      </label>
      <label className="grid grid-cols-[34px_1fr] items-center gap-1.5 text-kicker text-fg3">
        副标题
        <input
          value={subtitle}
          onChange={(e) => setSubtitle(e.target.value)}
          className="ctl h-7 w-full text-mini"
        />
      </label>
      <button
        type="button"
        className="btn btn-primary h-7 text-mini"
        disabled={busy}
        onClick={() => {
          setBusy(true);
          void onSave(slot, title, subtitle).finally(() => setBusy(false));
        }}
      >
        {busy ? '保存中…' : '保存标题'}
      </button>
    </div>
  );
}
