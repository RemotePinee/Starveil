/**
 * 首页编排：左（模块开关/顺序 + 底栏配置）/ 中（客户端预览）/ 右（片库选片）。
 *
 * 数据契约（与客户端 + 插件一致）：
 * - `home_modules`：首页模块顺序，勾掉即从数组里去掉；
 * - `bottom_tabs`：`{id,label,icon,visible,order,mode}`，最多 5 个可见；
 * - `bottom_tab_icons`：底栏是否画图标，关掉后客户端只画文字、字号放大一档。
 * 这三个都是 setting 里的 JSON，保存即生效。
 *
 * 保存策略见 lib/use-save-queue：单飞 + 合并 + 失败回滚，
 * 不再"先改 state 再 await"，也不会出现两次并发 PUT 互相覆盖。
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { useSaveQueue } from '@/lib/use-save-queue';
import { PhonePreview, type PreviewDock, type PreviewVod } from './PhonePreview';
import { WebPreview } from './WebPreview';
import type { PreviewTrailerConfig, PreviewTrailerItem } from './WebTrailerPreview';
import { LibraryPanel } from './compose/LibraryPanel';
import { ModulePanel } from './compose/ModulePanel';
import { usePreviewVods } from './compose/usePreviewVods';
import {
  ALL_MODULES,
  DEFAULT_DOCK,
  applyDockRules,
  buildItems,
  parseDock,
  parseList,
  type ComposeConfig,
  type DockTab,
  type Row,
} from './compose/model';

type Rows = { banners: Row[]; blocks: Row[]; links: Row[] };

type ComposeData = { config: ComposeConfig; rows: Rows; memberOff: boolean; trailer: PreviewTrailerConfig };

export function ComposePage() {
  const [authed, setAuthed] = useState(true);
  const [config, setConfig] = useState<ComposeConfig>({ modules: [], dock: DEFAULT_DOCK, icons: true });
  // 会员体系关掉后：底栏会员行整行锁定（图标/去向/名称钉住），预览里也不再出现
  const [memberOff, setMemberOff] = useState(false);
  const [rows, setRows] = useState<Rows>({ banners: [], blocks: [], links: [] });
  const [trailer, setTrailer] = useState<PreviewTrailerConfig>({ mode: 'plain', items: [] });
  const [current, setCurrent] = useState('hot');
  const [surface, setSurface] = useState<'app' | 'web'>('app');
  const [keyword, setKeyword] = useState('');
  const [results, setResults] = useState<PreviewVod[]>([]);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  // 上一轮提交是否挤掉了底栏（决定保存成功后显示哪句提示）
  const droppedNotice = useRef(false);

  const query = useQuery({
    queryKey: ['compose'],
    queryFn: fetchCompose,
    // 编排页要所见即所得：切页回来或切回浏览器标签页时立刻重拉最新配置与片单，不吃 30s 缓存
    staleTime: 0,
    refetchOnMount: 'always',
    refetchOnWindowFocus: true,
  });

  const { submit, markSaved, saving } = useSaveQueue<ComposeConfig>({
    persist: async (next) => {
      await api.put('settings', { items: buildItems(next, memberOff) });
    },
    rollback: (next) => setConfig(next),
    onError: (err) => {
      setNotice('');
      setError(errorText(err, '保存失败，请重试'));
    },
    onSaved: () => {
      setError('');
      // 刚提示过"挤掉了某一栏"就别用"已保存"盖掉它——那条才是运营要知道的
      if (!droppedNotice.current) setNotice('已保存');
    },
  });

  // 首次拿到数据时初始化本地配置，之后保留未同步的拖拽顺序不被查询覆盖。
  const initialized = useRef(false);
  const rowsDirty = useRef(false);
  useEffect(() => {
    if (!query.data || initialized.current) return;
    initialized.current = true;
    setConfig(query.data.config);
    setRows(query.data.rows);
    setMemberOff(query.data.memberOff);
    setTrailer(query.data.trailer);
    markSaved(query.data.config);
  }, [query.data, markSaved]);

  /** 重新进页面时用最新 rows 与预告片单刷新（本地有未同步编辑时不覆盖 rows）。 */
  useEffect(() => {
    if (!query.data) return;
    setTrailer(query.data.trailer);
    if (!rowsDirty.current) setRows(query.data.rows);
  }, [query.data]);

  useEffect(() => {
    if (query.error instanceof AuthError) setAuthed(false);
  }, [query.error]);

  useAuthGuard(authed);

  /**
   * 首页三张表的本地行状态。
   *
   * query 只在首次进页面时初始化；编辑动作保存成功后必须直接改这里。
   * 只 invalidate 不写本地的话，initialized 会挡住新数据，预览要整页刷新才更新。
   */
  const putBlock = useCallback((next: Row) => {
    rowsDirty.current = true;
    setRows((prev) => {
      const id = Number(next.id);
      const exists = prev.blocks.some((b) => Number(b.id) === id);
      return {
        ...prev,
        blocks: exists ? prev.blocks.map((b) => (Number(b.id) === id ? next : b)) : [...prev.blocks, next],
      };
    });
  }, []);

  /**
   * commit 把一次修改规范化成整份配置，再交给串行队列。
   *
   * 规范化（会员行锁定、可见栏最多 5 个）放在提交前做，
   * UI 上看到的就是最终会存下去的东西。
   */
  const commit = (next: ComposeConfig) => {
    const { dock, dropped } = applyDockRules(next.dock, memberOff);
    const normalized: ComposeConfig = { ...next, dock };
    setConfig(normalized);
    setError('');
    droppedNotice.current = dropped.length > 0;
    if (droppedNotice.current) setNotice(`会员入口已恢复，挤掉了「${dropped[0]}」`);
    submit(normalized);
  };

  const { preview, remember: rememberVod } = usePreviewVods(rows.blocks, query.dataUpdatedAt);
  // 预览只画首页/全局（category_id=0）：Web 首页与 App「推荐」Tab 的取数口径一致；
  // 分类专属配置只在 App 对应 Tab 生效，不能串进首页预览。
  const isGlobal = (row: Row) => Number(row.category_id ?? 0) === 0;
  const blocksOf = (slot: string) =>
    rows.blocks.filter((b) => b.slot === slot && b.status === 'published' && isGlobal(b));
  const previewBanners = rows.banners
    .filter((b) => b.status === 'published' && isGlobal(b))
    .map((b) => ({
      id: Number(b.id),
      title: String(b.title ?? ''),
      subtitle: String(b.subtitle ?? ''),
      pic: String(b.pic ?? ''),
    }));
  const previewLinks = rows.links
    .filter((l) => l.status === 'published' && isGlobal(l))
    .map((l) => ({
      title: String(l.title ?? ''),
      subtitle: String(l.subtitle ?? ''),
      pic: String(l.bg ?? ''),
    }));

  /** group 取某个位置的内容组，标题与副标题均以数据库配置为准。 */
  const group = (slot: string, fallback: string) => {
    const block = blocksOf(slot)[0];
    return {
      title: String(block?.title ?? '') || fallback,
      subtitle: String(block?.subtitle ?? ''),
      vods: block ? preview([block]) : [],
    };
  };

  /** 当前模块已配置的影片（首页栏目取第一个 home 区块）。 */
  const configuredVods: PreviewVod[] =
    current === 'banner' || current === 'links'
      ? []
      : preview(blocksOf(current === 'blocks' ? 'home' : current));

  const currentBlock = blocksOf(current === 'blocks' ? 'home' : current)[0];
  const enabledModules = config.modules.filter((m) => m.on).map((m) => m.key);

  const toggleModule = (key: string) =>
    commit({
      ...config,
      modules: config.modules.map((m) => (m.key === key ? { ...m, on: !m.on } : m)),
    });

  /** reorder 把 from 位置的行插到 to 位置（拖拽排序用）。 */
  const reorder = (from: number, to: number) => {
    const next = [...config.modules];
    const [row] = next.splice(from, 1);
    if (!row) return;
    next.splice(to, 0, row);
    commit({ ...config, modules: next });
  };

  async function search() {
    setError('');
    try {
      const q = keyword.trim();
      const res = await api.get<{
        list: { vod_id: number; vod_name: string; vod_pic?: string; vod_pic_slide?: string }[];
      }>(`vods?wd=${encodeURIComponent(q)}&limit=20`);
      setResults(
        (res.list ?? []).map((v) => ({
          id: v.vod_id,
          name: v.vod_name,
          pic: v.vod_pic,
          slide: v.vod_pic_slide,
        })),
      );
    } catch (err) {
      setError(errorText(err, '搜索失败，请重试'));
    }
  }

  /**
   * saveBlockTitle 保存某个位置的区块标题。
   *
   * 客户端读的是 `block.title`（留空回落到默认文案），所以改标题=改这一行；
   * 该位置还没有 block 时用最小字段新建一条，否则运营改完看不到效果。
   */
  async function saveBlockTitle(slot: string, title: string, subtitle: string) {
    const block = blocksOf(slot)[0];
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
    try {
      const res = await api.post<{ id: number }>('home/blocks', body);
      putBlock({ ...body, id: Number(res.id) });
      setNotice('标题已保存');
    } catch (err) {
      setError(errorText(err, '标题保存失败，请重试'));
    }
  }

  async function addVod(vod: PreviewVod) {
    const slot = current === 'blocks' ? 'home' : current;
    const block = blocksOf(slot)[0];
    if (!block) {
      setError('该模块还没有对应的内容组，请先在首页装修里新建');
      return;
    }
    const ids = Array.isArray(block.vod_ids) ? (block.vod_ids as number[]) : [];
    if (ids.includes(vod.id)) {
      setNotice('已在列表中');
      return;
    }
    try {
      await api.post('home/blocks', { ...block, vod_ids: [...ids, vod.id] });
      // 标题、已配置列表、App/Web 预览都读 rows，保存成功必须立刻写回，
      // 否则要整页刷新才能看到（query 只初始化一次）。
      putBlock({ ...block, vod_ids: [...ids, vod.id] });
      rememberVod(vod);
      setNotice(`已把「${vod.name}」加入该模块`);
    } catch (err) {
      setError(errorText(err, '加入失败，请重试'));
    }
  }

  /** removeVod 从当前模块里摘掉一部片，顺序保持其余不变。 */
  async function removeVod(vodID: number) {
    const slot = current === 'blocks' ? 'home' : current;
    const block = blocksOf(slot)[0];
    if (!block) return;
    const ids = (Array.isArray(block.vod_ids) ? (block.vod_ids as number[]) : []).filter(
      (id) => Number(id) !== vodID,
    );
    try {
      await api.post('home/blocks', { ...block, vod_ids: ids });
      putBlock({ ...block, vod_ids: ids });
      setNotice('已移除，配置页同步更新');
    } catch (err) {
      setError(errorText(err, '移除失败，请重试'));
    }
  }

  /* 首屏：铺三栏骨架，别先渲染一屏空模块再被数据填满 */

  return (
    /*
     * 三栏：模块列表 / 手机预览 / 模块配置。
     *
     * 列宽模板在 global.css 的 --compose-cols-* 里，类名侧走 Tailwind 的
     * grid-cols-(--var) 简写。
     *
     * 断点一律用内置的 md/lg/2xl，不用自定义的 tablet/desk/narrow：
     * tablet 与内置 md 同为 48rem，Tailwind 4 会把它排到媒体查询队列的末尾
     * （构建产物实测顺序 desk@1120 → narrow@1440 → tablet@768），
     * 于是在 1440 窗口下 tablet 的后应用、直接盖掉三栏规则。
     */
    <div className="grid min-h-0 flex-1 grid-cols-1 grid-rows-[auto] gap-[var(--sf-space-3)] overflow-y-auto md:grid-cols-(--compose-cols-tablet) md:grid-rows-[minmax(0,1fr)] md:overflow-visible lg:grid-cols-(--compose-cols-desk) 2xl:grid-cols-(--compose-cols-narrow)">
      {/* 左：模块与底栏 */}
      <ModulePanel
        modules={config.modules}
        dock={config.dock}
        dockIcons={config.icons}
        current={current}
        memberOff={memberOff}
        saving={saving}
        onPick={setCurrent}
        onToggleModule={toggleModule}
        onReorder={reorder}
        onDockChange={(dock: DockTab[]) => commit({ ...config, dock })}
        onToggleIcons={() => commit({ ...config, icons: !config.icons })}
      />

      {/* 中：客户端预览。直接坐在页面底上，靠投影分层，不要再套一大块背板 */}
      <section className="hidden min-h-0 flex-col items-center justify-center gap-3 py-2 lg:flex">
        <div className="flex w-full flex-wrap items-center justify-center gap-2">
          <div className="flex items-center gap-0.5 rounded-pill bg-tile p-1" role="tablist" aria-label="预览端">
            {([
              ['app', 'APP'],
              ['web', 'WEB'],
            ] as const).map(([value, label]) => (
              <button
                key={value}
                type="button"
                role="tab"
                aria-selected={surface === value}
                onClick={() => setSurface(value)}
                className={`rounded-pill px-3 py-1 text-kicker font-semibold transition ${
                  surface === value ? 'bg-lime text-ink' : 'text-fg3 hover:text-fg'
                }`}
              >
                {label}
              </button>
            ))}
          </div>
          <p className="text-kicker text-fg3">
            {surface === 'app'
              ? 'APP：推荐位按顶部分类 Tab 切片；轮播按分类配置'
              : 'WEB：无分类 Tab，热度榜/猜你喜欢按全库切片；轮播取首页轮播'}
          </p>
        </div>

        <div className="min-h-0 w-full flex-1">
          {surface === 'app' ? (
            <PhonePreview
              dockIcons={config.icons}
              dockTabs={
                config.dock
                  // 会员体系关闭时，客户端不画会员入口，预览也不该画（不然对不上真机）
                  .filter((t) => !(memberOff && t.id === 'member'))
                  .map((t) => ({ label: t.label, icon: t.icon, visible: t.visible })) as PreviewDock[]
              }
              modules={enabledModules}
              banners={previewBanners}
              links={previewLinks}
              featured={group('featured', '编辑精选')}
              blocks={blocksOf('home').map((b) => ({
                id: Number(b.id),
                title: String(b.title ?? ''),
                subtitle: String(b.subtitle ?? ''),
                layout: String(b.layout ?? 'row'),
                vods: preview([b]),
              }))}
              hot={group('hot', '热度榜')}
              guess={group('guess', '猜你喜欢')}
              continueWatching={preview(blocksOf('continue'))}
            />
          ) : (
            <WebPreview
              modules={enabledModules}
              banners={previewBanners}
              links={previewLinks}
              featured={group('featured', '编辑精选')}
              blocks={blocksOf('home').map((b) => ({
                id: Number(b.id),
                title: String(b.title ?? ''),
                subtitle: String(b.subtitle ?? ''),
                layout: String(b.layout ?? 'row'),
                vods: preview([b]),
              }))}
              hot={group('hot', '热度榜')}
              guess={group('guess', '猜你喜欢')}
              trailer={trailer}
            />
          )}
        </div>
      </section>

      {/* 右：片库选片 */}
      <LibraryPanel
        current={current}
        block={currentBlock}
        configuredVods={configuredVods}
        results={results}
        keyword={keyword}
        error={error}
        notice={notice}
        onKeyword={setKeyword}
        onSearch={() => void search()}
        onAddVod={(v) => void addVod(v)}
        onRemoveVod={(id) => void removeVod(id)}
        onSaveTitle={saveBlockTitle}
      />
    </div>
  );
}

type TrailerAssetRow = PreviewTrailerItem & { picked?: boolean; sort?: number };

/** fetchCompose 一次取回 settings、首页三张表以及预告预览配置。 */
async function fetchCompose(): Promise<ComposeData> {
  const [settings, banners, blocks, links, trailerCfg, trailerAssets] = await Promise.all([
    api.get<{ list: { key: string; value: string }[] }>('settings'),
    api.get<{ list: Row[] }>('home/banners'),
    api.get<{ list: Row[] }>('home/blocks'),
    api.get<{ list: Row[] }>('home/links'),
    api.get<{ mode?: 'plain' | 'matting' }>('trailer/config').catch(() => ({ mode: 'plain' as const })),
    api.get<{ list?: TrailerAssetRow[] }>('trailer/assets').catch(() => ({ list: [] })),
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
  const trailerItems = (trailerAssets.list ?? [])
    .filter((item) => item.picked)
    .sort((a, b) => Number(a.sort ?? 0) - Number(b.sort ?? 0));

  return {
    config: {
      modules: ordered.map((k) => ({ key: k, on: enabled.includes(k) })),
      dock: parseDock(map.bottom_tabs),
      icons: map.bottom_tab_icons !== '0',
    },
    rows: { banners: banners.list ?? [], blocks: blocks.list ?? [], links: links.list ?? [] },
    memberOff: map.member_enabled === '0',
    trailer: { mode: trailerCfg.mode === 'matting' ? 'matting' : 'plain', items: trailerItems },
  };
}

