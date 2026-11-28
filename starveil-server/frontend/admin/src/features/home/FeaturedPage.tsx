/**
 * 卡片位（编辑精选 / 热度榜 / 猜你喜欢）：顶部组信息 + 加入影片 + 已绑定影片列表。
 *
 * 接口：GET home/blocks、POST home/blocks（整块回写，vod_ids 的顺序就是展示顺序）；
 * 片名用 GET vods?ids=1,2,3&limit=60 批量取，取不到就退回显示 #id。
 * 组信息按 slot + category_id 定位：同一卡片位每个分类各一组，列表里没有时保存即新建。
 */
import { useEffect, useState } from 'react';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { MediaPicker } from '@/components/ui/MediaPicker';
import { Tooltip } from '@/components/ui/Tooltip';
import { VodPicker } from '@/components/ui/VodPicker';
import { Select } from '@/components/ui/Select';
import { CategorySelect } from './CategorySelect';
import { coverOf, type CardShape } from './compose/model';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

type Block = {
  id: number; title: string; subtitle: string; layout: string; slot: string;
  category_id: number; sort: number; status: string; vod_ids: number[] | null;
};
type Vod = { vod_id: number; vod_name: string; vod_pic?: string; vod_pic_slide?: string };
type Form = { title: string; subtitle: string; status: string; category_id: string };
type Row = Record<string, unknown>;

const EMPTY_BLOCKS: Block[] = [];
const EMPTY_VODS: Record<number, Vod> = {};

const POSITION_TEXT: Record<string, string> = { featured: '编辑精选', hot: '热度榜', guess: '猜你喜欢' };
/**
 * 两端卡片形态。app 为 null 表示两端同形，只出一个封面位。
 *
 * 依据（改这里之前先核对真机与真站）：
 *   Web  SpotlightRail 只有 guess 走竖卡，featured / hot 都是 16:9 横卡
 *   App  featured 已改成 16:9 宽卡（与 Web 同形），hot 仍是 0.66 竖卡、guess 竖网格
 * 所以 featured 两端同形，只出一个横图位；hot 两端相反，仍然各出一个。
 */
const SHAPES: Record<'featured' | 'hot' | 'guess', { web: CardShape; app: CardShape | null }> = {
  featured: { web: 'landscape', app: null },
  hot: { web: 'landscape', app: 'portrait' },
  guess: { web: 'portrait', app: null },
};
const STATUSES = [{ value: 'published', label: '已发布' }, { value: 'draft', label: '草稿' }, { value: 'offline', label: '已下线' }];
const BLANK: Form = { title: '', subtitle: '', status: 'published', category_id: '0' };
const NO_IDS: number[] = [];

function parseIDs(raw: string): number[] {
  const ids = raw.split(',').map((s) => Number(s.trim())).filter((n) => Number.isInteger(n) && n > 0);
  return [...new Set(ids)];
}

export function FeaturedPage({ position }: { position: 'featured' | 'hot' | 'guess' }) {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [form, setForm] = useState<Form>(BLANK);
  const [cat, setCat] = useState('0');
  const [input, setInput] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);
  // 选片面板：点中一张就加入，替代「先查 id 再回来粘」的流程
  const [picking, setPicking] = useState(false);
  // 正在换哪张封面：点列表里的封面图打开选图弹层
  const [editing, setEditing] = useState<{ vodID: number; field: 'poster' | 'backdrop' } | null>(null);

  const blocksQuery = useQuery({
    queryKey: ['home', 'blocks'],
    queryFn: async () => (await api.get<{ list: Block[] }>('home/blocks')).list ?? EMPTY_BLOCKS,
  });

  useEffect(() => {
    if (blocksQuery.isSuccess) setAuthed(true);
  }, [blocksQuery.isSuccess]);

  useEffect(() => {
    if (!blocksQuery.error) return;
    if (blocksQuery.error instanceof AuthError) setAuthed(false);
    else setError(errorText(blocksQuery.error, '内容组加载失败，请重试'));
  }, [blocksQuery.error]);

  useAuthGuard(authed);

  const rows = blocksQuery.data ?? EMPTY_BLOCKS;
  // 同一 slot 每个分类各一组；0 是首页/全局，切 App 分类 Tab 时叠加自己的组。
  const block = rows.find((b) => b.slot === position && String(b.category_id) === cat) ?? null;
  const ids = block?.vod_ids ?? NO_IDS;
  const idsKey = ids.join(',');

  // 分类变化（或保存后重新拉取）时把右侧表单切到该分类的组；不覆盖用户正在输入的内容。
  useEffect(() => {
    setForm(block
      ? { title: block.title, subtitle: block.subtitle, status: block.status, category_id: String(block.category_id) }
      : { ...BLANK, category_id: cat });
  }, [block, cat]);

  const vodsQuery = useQuery({
    queryKey: ['vods', 'by-ids', idsKey],
    queryFn: async () => {
      const res = await api.get<{ list: Vod[] }>(`vods?ids=${idsKey}&limit=60`);
      const next: Record<number, Vod> = {};
      for (const v of res.list ?? []) next[v.vod_id] = v;
      return next;
    },
    enabled: ids.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
  const vods = ids.length > 0 ? (vodsQuery.data ?? EMPTY_VODS) : EMPTY_VODS;

  const reloadBlocks = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['home', 'blocks'] }),
    queryClient.invalidateQueries({ queryKey: ['compose'] }),
  ]);

  /** 整块回写：带上 block 的全部字段，只换 vod_ids。 */
  async function postIds(next: number[], message: string) {
    if (!block) return;
    setBusy(true);
    setError('');
    try {
      await api.post<{ id: number }>('home/blocks', { ...block, vod_ids: next });
      setNotice(message);
      await reloadBlocks();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function saveGroup() {
    if (!form.title.trim()) {
      setError('标题不能为空');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api.post<{ id: number }>('home/blocks', {
        id: block?.id ?? 0,
        title: form.title.trim(),
        subtitle: form.subtitle.trim(),
        layout: block?.layout ?? 'row',
        slot: position,
        category_id: Number(cat),
        sort: block?.sort ?? 0,
        status: form.status,
        vod_ids: block?.vod_ids ?? NO_IDS,
      });
      setNotice('已保存组信息');
      await reloadBlocks();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  function addVods() {
    if (!block) {
      setError('该卡片位还没有内容组，先填标题并保存组信息');
      return;
    }
    const extra = parseIDs(input);
    if (extra.length === 0) {
      setError('请填逗号分隔的 vod_id');
      return;
    }
    const current = block.vod_ids ?? NO_IDS;
    const merged = [...new Set([...current, ...extra])];
    if (merged.length === current.length) {
      setNotice('这些影片已经在列表里了');
      return;
    }
    setInput('');
    void postIds(merged, `已加入 ${merged.length - current.length} 部影片`);
  }

  /** 选片面板点中一张：已在列表里就提示，否则追加到末尾（顺序即展示顺序）。 */
  function addOne(vodID: number) {
    setPicking(false);
    if (!block) {
      setError('该卡片位还没有内容组，先填标题并保存组信息');
      return;
    }
    const current = block.vod_ids ?? NO_IDS;
    if (current.includes(vodID)) {
      setNotice('这部影片已经在列表里了');
      return;
    }
    void postIds([...current, vodID], '已加入 1 部影片');
  }

  /**
   * 保存换过的封面。
   *
   * 只传要改的那一个字段：后端 `vods/update` 对其余字段是「空值不覆盖」，
   * 这样换一张竖图不会顺手把横图或分类状态冲掉。
   */
  async function saveCover(url: string) {
    const target = editing;
    setEditing(null);
    if (!target || !url.trim()) return;
    const value = url.trim();
    try {
      await api.post('vods/update', target.field === 'backdrop'
        ? { id: target.vodID, backdrop: value }
        : { id: target.vodID, poster: value });
      const patch = target.field === 'backdrop' ? { vod_pic_slide: value } : { vod_pic: value };
      queryClient.setQueriesData<Record<number, Vod>>({ queryKey: ['vods', 'by-ids'] }, (prev) => {
        const cur = prev?.[target.vodID];
        if (!prev || !cur) return prev;
        return { ...prev, [target.vodID]: { ...cur, ...patch } };
      });
      void queryClient.invalidateQueries({ queryKey: ['resource', 'vods'] });
      void queryClient.invalidateQueries({ queryKey: ['compose'] });
      setNotice('封面已更新');
    } catch (err) {
      setError(errorText(err, '换封面失败，请重试'));
    }
  }

  function move(vodID: number, delta: number) {
    const next = [...ids];
    const from = next.indexOf(vodID);
    const to = from + delta;
    if (from < 0 || to < 0 || to >= next.length) return;
    next.splice(to, 0, ...next.splice(from, 1));
    void postIds(next, `已${delta < 0 ? '上移' : '下移'}影片 #${vodID}`);
  }

  function removeVod(vodID: number) {
    void postIds(ids.filter((id) => id !== vodID), `已移除影片 #${vodID}`);
  }

  const shapes = SHAPES[position];
  const listRows: Row[] = ids.map((id, i) => {
    const vod = vods[id];
    return {
      id: String(id),
      vod_id: id,
      name: vod?.vod_name || `#${id}`,
      order: i + 1,
      web_cover: vod ? coverOf(vod, shapes.web) : '',
      app_cover: shapes.app && vod ? coverOf(vod, shapes.app) : '',
    };
  });


  return (
    <div className="workbench">
      <section className="pane">
        <div className="pane-head">
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">卡片位 / {position}</b>
            <h2 className="truncate text-sm font-semibold tracking-tight text-fg">{POSITION_TEXT[position]}</h2>
          </div>
          <span className="badge">{block ? `${ids.length} 部` : '未创建'}</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void saveGroup()}>
            {busy ? '保存中…' : '保存组信息'}
          </button>
        </div>

        <div className="pane-body">
          <div className="flex flex-wrap items-end gap-3 border-b border-soft p-4">
            <label className="flex min-w-44 flex-1 flex-col gap-1.5" htmlFor="featured-group-title">
              <span className="text-mini text-fg3">组标题</span>
              <input
                className="ctl" id="featured-group-title" value={form.title}
                onChange={(e) => setForm((prev) => ({ ...prev, title: e.target.value }))}
              />
            </label>
            <label className="flex min-w-44 flex-1 flex-col gap-1.5" htmlFor="featured-group-subtitle">
              <span className="text-mini text-fg3">组副标题</span>
              <input
                className="ctl" id="featured-group-subtitle" value={form.subtitle}
                onChange={(e) => setForm((prev) => ({ ...prev, subtitle: e.target.value }))}
              />
            </label>
            <label className="flex w-40 flex-col gap-1.5" htmlFor="featured-group-category">
              <span className="text-mini text-fg3">分类 <em className="not-italic text-kicker text-fg3">0 = 首页/全局，分类组只在 App 对应 Tab 生效</em></span>
              <CategorySelect value={cat} onChange={setCat} id="featured-group-category" />
            </label>
            <label className="flex w-32 flex-col gap-1.5" htmlFor="featured-group-status">
              <span className="text-mini text-fg3">状态</span>
              <Select
                value={form.status} options={STATUSES} ariaLabel="状态" id="featured-group-status"
                onChange={(v) => setForm((prev) => ({ ...prev, status: v }))}
              />
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-2 border-b border-soft px-4 py-2.5">
            <span className="text-kicker uppercase tracking-[0.2em] text-fg3">加入影片</span>
            <input
              className="ctl max-w-64" placeholder="逗号分隔的 vod_ids，如 12,34" value={input}
              onChange={(e) => setInput(e.target.value)}
            />
            <button type="button" className="btn btn-ghost" disabled={busy} onClick={addVods}>
              加入
            </button>
            <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => setPicking(true)}>
              选片
            </button>
            <span className="flex-1" />
            <span className="text-kicker text-fg3">排序即客户端展示顺序</span>
          </div>

          <DataTable
            idKey="id"
            rows={listRows}
            empty={block ? '这个卡片位还没有影片' : '该卡片位还没有内容组，先填标题并保存组信息'}
            columns={[
              { key: 'vod_id', label: '影片ID', width: 'w-20', numeric: true },
              { key: 'name', label: '片名', strong: true },
              ...coverColumns(shapes, (vodID, field) => setEditing({ vodID, field })),
              { key: 'order', label: '排序', width: 'w-14', numeric: true },
            ]}
            actions={(row) => {
              const vodID = Number(row.vod_id);
              const index = ids.indexOf(vodID);
              return (
                <>
                  <button
                    type="button" className="row-act" disabled={busy || index <= 0}
                    onClick={() => move(vodID, -1)}
                  >
                    上移
                  </button>
                  <button
                    type="button" className="row-act ml-1" disabled={busy || index < 0 || index >= ids.length - 1}
                    onClick={() => move(vodID, 1)}
                  >
                    下移
                  </button>
                  <button
                    type="button" className="row-act row-act-danger ml-1" disabled={busy}
                    onClick={() => removeVod(vodID)}
                  >
                    移除
                  </button>
                </>
              );
            }}
          />
        </div>
      </section>

      <VodPicker
        open={picking}
        onClose={() => setPicking(false)}
        picked={ids}
        onPick={(v) => addOne(v.vod_id)}
      />

      {/* 换封面：点列表里的封面图打开，选中即写回影片本身 */}
      <MediaPicker
        open={editing !== null}
        onClose={() => setEditing(null)}
        onPick={(url) => void saveCover(url)}
      />

    </div>
  );
}

/** 封面列的悬浮说明。按端写清「长什么样」，不要写抽象的「横版优先」。 */
const COVER_TIP = {
  web: 'Web 端这个模块是 16:9 横卡，取横版海报；源站没有横图时退回竖图裁切',
  app: 'App 端这个模块是竖卡（热度榜 0.66），只能用竖版海报',
  same: '两端同形：都用竖版海报（猜你喜欢 Web 3:4、App 0.66）',
  sameLandscape: '两端同形：都是 16:9 横卡，取横版海报（backdrop），缺横图时退回竖图裁切',
};

/** 封面列：两端形态一致时一个，不一致时 Web / App 各一个。 */
function coverColumns(
  shapes: { web: CardShape; app: CardShape | null },
  onEdit: (vodID: number, field: 'poster' | 'backdrop') => void,
) {
  if (!shapes.app) {
    // 两端同形：按形状给标签与说明，别再写死"竖"
    const landscape = shapes.web === 'landscape';
    return [
      coverColumn(
        'web_cover',
        landscape ? '封面（横）' : '封面（竖）',
        shapes.web,
        landscape ? COVER_TIP.sameLandscape : COVER_TIP.same,
        onEdit,
      ),
    ];
  }
  return [
    coverColumn('web_cover', 'Web 封面（横）', shapes.web, COVER_TIP.web, onEdit),
    coverColumn('app_cover', 'App 封面（竖）', shapes.app, COVER_TIP.app, onEdit),
  ];
}

function coverColumn(
  key: string,
  label: string,
  shape: CardShape,
  tip: string,
  onEdit: (vodID: number, field: 'poster' | 'backdrop') => void,
) {
  return {
    key,
    label,
    width: shape === 'landscape' ? 'w-24' : 'w-16',
    sortable: false,
    labelNode: <Tooltip text={tip}>{label}</Tooltip>,
    // 点封面直接换图：横卡改 backdrop、竖卡改 poster，与取图规则同源
    render: (row: Row) => (
      <button
        type="button"
        title="点击换图"
        onClick={() => onEdit(Number(row.vod_id), shape === 'landscape' ? 'backdrop' : 'poster')}
        className="block cursor-pointer"
      >
        <MiniCover src={String(row[key] ?? '')} shape={shape} />
      </button>
    ),
  };
}

/** 列表里的小封面：横卡 16:9、竖卡 3:4。缺图给「空」，不拿另一端凑。 */
function MiniCover({ src, shape }: { src: string; shape: CardShape }) {
  // 两种形态统一 36px 高：竖卡若用 48px，同一行里横竖两个框会一高一低，
  // 行高也被竖卡撑大，看起来像没对齐。宽度按各自比例给（16:9 / 3:4）。
  const size = shape === 'landscape' ? 'h-9 w-16' : 'h-9 w-7';
  if (!src) {
    return (
      <span className={`block ${size} rounded-card bg-tile text-center text-kicker leading-9 text-fg3`}>空</span>
    );
  }
  return <img src={src} alt="" className={`block ${size} rounded-card object-cover`} />;
}
