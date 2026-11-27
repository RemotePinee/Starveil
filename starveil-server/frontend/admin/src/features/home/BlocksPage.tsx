/**
 * 首页栏目：左侧一行一个栏目（行内可加片）+ 右侧编辑面板。
 *
 * 只管理 `slot=home`。编辑精选/热度榜/猜你喜欢是三个固定推荐位，
 * 分别走各自的页面；同一张 home_block 表不等于同一种运营概念。
 *
 * 接口：GET home/blocks、POST home/blocks、DELETE home/blocks/{id}。
 * 保存时带完整字段 + vod_ids：服务层按数组顺序重写 home_block_vod
 * （顺序即客户端展示顺序），所以「加片」也是整块回写。
 */
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { VodPicker } from '@/components/ui/VodPicker';
import { BlockVodList } from './BlockVodList';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Select } from '@/components/ui/Select';
import { Tooltip } from '@/components/ui/Tooltip';
import { CategorySelect } from './CategorySelect';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

type Block = {
  id: number; title: string; subtitle: string; layout: string; slot: string;
  category_id: number; sort: number; status: string; vod_ids: number[] | null;
};

const EMPTY_BLOCKS: Block[] = [];

/** 表单里的数字一律存字符串；vod_ids 存「逗号分隔」的原文，保存时再解析。 */
type Form = {
  id: number; title: string; subtitle: string; layout: string;
  category_id: string; sort: string; status: string; vod_ids: string;
};

const LAYOUTS = [{ value: 'row', label: '横排' }, { value: 'grid2', label: '两列' }, { value: 'grid3', label: '三列' }];
const STATUSES = [{ value: 'published', label: '已发布' }, { value: 'draft', label: '草稿' }, { value: 'offline', label: '已下线' }];
const STATUS_TEXT: Record<string, string> = { published: '已发布', draft: '草稿', offline: '已下线' };

function intOf(raw: string): number {
  const n = Number(raw.trim());
  return Number.isFinite(n) ? Math.trunc(n) : 0;
}

/** 解析「1,2,3」：丢弃非法片段并按首次出现去重（顺序照填的来）。 */
function parseIDs(raw: string): number[] {
  const ids = raw.split(',').map((s) => Number(s.trim())).filter((n) => Number.isInteger(n) && n > 0);
  return [...new Set(ids)];
}

const BLANK: Form = {
  id: 0, title: '', subtitle: '', layout: 'row',
  category_id: '0', sort: '0', status: 'published', vod_ids: '',
};

function toForm(b: Block): Form {
  return {
    id: b.id, title: b.title, subtitle: b.subtitle, layout: b.layout,
    category_id: String(b.category_id), sort: String(b.sort), status: b.status,
    vod_ids: (b.vod_ids ?? []).join(','),
  };
}

export function BlocksPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [form, setForm] = useState<Form>(BLANK);
  const [adds, setAdds] = useState<Record<number, string>>({});
  const [confirmID, setConfirmID] = useState(0);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);
  // 正在给哪个栏目选片；null 表示弹层关着。选片面板替代手填 vod_id 的流程。
  const [picking, setPicking] = useState<Block | null>(null);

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
    else setError(errorText(blocksQuery.error, '首页栏目加载失败，请重试'));
  }, [blocksQuery.error]);

  useAuthGuard(authed);

  const rows = useMemo(
    () => (blocksQuery.data ?? EMPTY_BLOCKS).filter((b) => b.slot === 'home'),
    [blocksQuery.data],
  );
  // 当前正在编辑的栏目（右侧表单对应的那条）。影片列表要用它的 layout 定横竖。
  const editingBlock = rows.find((b) => b.id === form.id);
  const loading = blocksQuery.isLoading;
  const reloadBlocks = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['home', 'blocks'] }),
    queryClient.invalidateQueries({ queryKey: ['compose'] }),
  ]);

  function createNew() {
    setForm(BLANK);
    setConfirmID(0);
    setError('');
    setNotice('新增首页栏目：填好标题后保存');
  }

  function pick(b: Block) {
    setForm(toForm(b));
    setConfirmID(0);
    setError('');
    setNotice(`正在编辑「${b.title}」`);
  }

  function edit<K extends keyof Form>(key: K, value: Form[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
  }

  async function save() {
    if (!form.title.trim()) {
      setError('标题不能为空');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ id: number }>('home/blocks', {
        ...form,
        slot: 'home',
        title: form.title.trim(), subtitle: form.subtitle.trim(),
        category_id: intOf(form.category_id), sort: intOf(form.sort), vod_ids: parseIDs(form.vod_ids),
      });
      setForm((prev) => ({ ...prev, id: res.id }));
      setNotice('已保存');
      await reloadBlocks();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    if (id <= 0) return;
    setBusy(true);
    setError('');
    try {
      await api.del(`home/blocks/${id}`);
      if (form.id === id) setForm(BLANK);
      setConfirmID(0);
      setNotice('已删除');
      await reloadBlocks();
    } catch (err) {
      setError(errorText(err, '删除失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  /** 把一批 id 并进栏目并回写。输入框与选片面板共用这一段，避免两条路径行为不一致。 */
  async function commitIds(b: Block, extra: number[]) {
    if (extra.length === 0) {
      setError('请填逗号分隔的 vod_id，或点「选片」挑');
      return;
    }
    const current = b.vod_ids ?? [];
    const merged = [...new Set([...current, ...extra])];
    if (merged.length === current.length) {
      setNotice('这些影片已经在该栏目里了');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api.post<{ id: number }>('home/blocks', { ...b, vod_ids: merged });
      setAdds((prev) => ({ ...prev, [b.id]: '' }));
      await reloadBlocks();
      /*
       * form 是独立于 rows 的草稿，必须跟着同步。
       * 不同步的话：选片加进来 → 右侧「已配影片」立刻能看到 → 点「保存」时提交的
       * 还是旧 vod_ids，刚加的那几部被这次保存覆盖掉，表现就是「加了片，一保存就消失」。
       */
      setForm((prev) => (prev.id === b.id ? { ...prev, vod_ids: merged.join(',') } : prev));
      setNotice(`「${b.title}」新增 ${merged.length - current.length} 部影片`);
    } catch (err) {
      setError(errorText(err, '加片失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  /** 行内加片：解析输入框，与已有 vod_ids 合并去重后整块回写。 */
  async function addVods(b: Block) {
    await commitIds(b, parseIDs(adds[b.id] ?? ''));
  }


  return (
    <div className="workbench with-side">
      <section className="pane">
        <div className="pane-head">
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">首页栏目 / blocks</b>
            <h2 className="truncate text-sm font-semibold tracking-tight text-fg">首页栏目</h2>
          </div>
          <span className="badge">{rows.length}</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={createNew}>新增</button>
        </div>

        <div className="pane-body">
          <div className="flex flex-col gap-1 p-2">
            {rows.map((b) => (
              <div
                key={b.id}
                className={`rounded-control bg-tile2 px-2.5 py-2 transition-colors ${
                  form.id === b.id ? 'shadow-[inset_2px_0_0_var(--sf-lime)]' : ''
                }`}
              >
                <div className="flex items-center gap-2">
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-mini font-semibold text-fg">{b.title || '未命名栏目'}</span>
                    <span className="block truncate text-kicker text-fg3">{b.subtitle || '—'}</span>
                  </span>
                  <Chip text={b.layout} />
                  <Chip text={`分类 ${b.category_id}`} />
                  <span className="shrink-0 font-mono text-kicker text-fg3">{(b.vod_ids ?? []).length} 片</span>
                  <span className="shrink-0 font-mono text-kicker text-fg3">#{b.sort}</span>
                  <StatusPill status={b.status} />
                  <button type="button" className="row-act" onClick={() => pick(b)}>编辑</button>
                  {confirmID === b.id
                    ? <button type="button" className="row-act row-act-danger" disabled={busy} onClick={() => void remove(b.id)}>确认删除</button>
                    : <button type="button" className="row-act row-act-danger" onClick={() => setConfirmID(b.id)}>删除</button>}
                </div>
                <div className="mt-1.5 flex items-center gap-1.5">
                  <input className="ctl h-6 max-w-72" style={{ background: 'var(--sf-tile)' }} placeholder="加片：逗号分隔的 vod_ids" value={adds[b.id] ?? ''}
                    onChange={(e) => setAdds((prev) => ({ ...prev, [b.id]: e.target.value }))} />
                  <button type="button" className="row-act inline-flex items-center" style={{ background: 'var(--sf-tile)', height: 'var(--sf-control-height)' }} disabled={busy} onClick={() => void addVods(b)}>加入</button>
                  <button type="button" className="row-act inline-flex items-center" style={{ background: 'var(--sf-tile)', height: 'var(--sf-control-height)' }} disabled={busy} onClick={() => setPicking(b)}>选片</button>
                </div>
              </div>
            ))}
            {rows.length === 0 ? <p className="empty">{loading ? '加载中…' : '还没有首页栏目'}</p> : null}
          </div>
        </div>
      </section>

      <SplitHandle target="side" />

      <section className="pane">
        <div className="pane-head">
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">
              {form.id > 0 ? `编辑 #${form.id}` : '新增首页栏目'}
            </b>
            <h3 className="truncate text-sm font-semibold tracking-tight text-fg">{form.title || '未命名栏目'}</h3>
          </div>
          <span className="flex-1" />
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
            {busy ? '保存中…' : '保存'}
          </button>
        </div>

        <div className="pane-body">
          <div className="grid grid-cols-2 gap-3 p-4">
            <Field label="标题"><input className="ctl" value={form.title} onChange={(e) => edit('title', e.target.value)} /></Field>
            <Field label="副标题"><input className="ctl" value={form.subtitle} onChange={(e) => edit('subtitle', e.target.value)} /></Field>
            <Field label="排版" hint="layout"><Select value={form.layout} options={LAYOUTS} onChange={(v) => edit('layout', v)} ariaLabel="排版" /></Field>
            <Field label="分类" hint="0 = 首页/全局；分类位只对 App 对应 Tab 生效">
              <CategorySelect value={form.category_id} onChange={(v) => edit('category_id', v)} />
            </Field>
            <Field label="排序" hint="小的在前">
              <input className="ctl" inputMode="numeric" value={form.sort} onChange={(e) => edit('sort', e.target.value)} />
            </Field>
            <Field label="状态"><Select value={form.status} options={STATUSES} onChange={(v) => edit('status', v)} ariaLabel="状态" /></Field>
            <Field label="影片 id" hint="逗号分隔">
              <input className="ctl" value={form.vod_ids} onChange={(e) => edit('vod_ids', e.target.value)} />
            </Field>
          </div>

          {/* 已配影片：封面可点换图，顺序即客户端展示顺序 */}
          {editingBlock ? (
            <div className="border-t border-soft">
              <div className="px-4 py-2 text-kicker uppercase tracking-[0.2em] text-fg3">已配影片</div>
              <BlockVodList
                block={editingBlock}
                onChanged={async (ids) => {
                  await reloadBlocks();
                  setForm((prev) => (prev.id === editingBlock.id ? { ...prev, vod_ids: ids.join(',') } : prev));
                }}
                onError={setError}
                onNotice={setNotice}
              />
            </div>
          ) : null}
        </div>

        <div className="pane-foot">
          <span className="text-kicker text-fg3">{parseIDs(form.vod_ids).length} 部影片</span>
          <span className="flex-1" />
          {form.id <= 0 ? <span className="text-kicker text-fg3">新增模式：保存后写入 home_block 表</span> : null}
          {form.id > 0 && (confirmID === form.id
            ? <button type="button" className="btn btn-danger" disabled={busy} onClick={() => void remove(form.id)}>确认删除</button>
            : <button type="button" className="row-act row-act-danger" onClick={() => setConfirmID(form.id)}>删除</button>)}
        </div>
      </section>

      {/* 选片面板：点中即加入，替代「先去片库查 id 再回来贴」的流程 */}
      <VodPicker
        open={picking !== null}
        onClose={() => setPicking(null)}
        picked={picking?.vod_ids ?? []}
        onPick={(v) => {
          const target = picking;
          setPicking(null);
          if (target) void commitIds(target, [v.vod_id]);
        }}
      />

    </div>
  );
}

function Chip({ text }: { text: string }) {
  return <span className="shrink-0 rounded-chip bg-soft px-1.5 py-0.5 font-mono text-kicker text-fg2">{text}</span>;
}

/** 表单行：标签在上、控件统一高度，与其它后台页保持一套节奏。 */
function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="flex min-h-5 min-w-0 items-center gap-1 text-mini text-fg3">
        <span className="shrink-0">{label}</span>
        {hint ? (
          <span className="min-w-0 flex-1">
            <Tooltip text={hint}>
              <em className="block w-full truncate not-italic text-kicker text-fg3">{hint}</em>
            </Tooltip>
          </span>
        ) : null}
      </span>
      {children}
    </label>
  );
}

function StatusPill({ status }: { status: string }) {
  const tone = status === 'published' ? 'bg-soft text-success'
    : status === 'offline' ? 'bg-soft text-tomato' : 'bg-tile2 text-fg3';
  return (
    <span className={`shrink-0 rounded-chip px-1.5 py-0.5 text-kicker font-semibold ${tone}`}>
      {STATUS_TEXT[status] ?? '未知'}
    </span>
  );
}
