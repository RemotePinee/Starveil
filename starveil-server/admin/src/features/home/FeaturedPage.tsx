/**
 * 卡片位（编辑精选 / 热度榜 / 猜你喜欢）：顶部组信息 + 加入影片 + 已绑定影片列表。
 *
 * 接口：GET home/blocks、POST home/blocks（整块回写，vod_ids 的顺序就是展示顺序）；
 * 片名用 GET vods?ids=1,2,3&limit=60 批量取，取不到就退回显示 #id。
 * 组信息存的是该 slot 的第一个 block：列表里本来就没有，保存时新建一个。
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { DataTable } from '@/components/ui/DataTable';
import { PageSkeleton } from '@/components/ui/PageSkeleton';
import { Select } from '@/components/ui/Select';
import { Toast } from '@/components/ui/Toast';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

type Block = {
  id: number; title: string; subtitle: string; layout: string; slot: string;
  category_id: number; sort: number; status: string; vod_ids: number[] | null;
};
type Vod = { vod_id: number; vod_name: string; vod_pic?: string };
type Form = { title: string; subtitle: string; status: string };
type Row = Record<string, unknown>;

const POSITION_TEXT: Record<string, string> = { featured: '编辑精选', hot: '热度榜', guess: '猜你喜欢' };
const STATUSES = [{ value: 'published', label: '已发布' }, { value: 'draft', label: '草稿' }, { value: 'offline', label: '已下线' }];
const BLANK: Form = { title: '', subtitle: '', status: 'published' };
const NO_IDS: number[] = [];

function parseIDs(raw: string): number[] {
  const ids = raw.split(',').map((s) => Number(s.trim())).filter((n) => Number.isInteger(n) && n > 0);
  return [...new Set(ids)];
}

export function FeaturedPage({ position }: { position: 'featured' | 'hot' | 'guess' }) {
  const [authed, setAuthed] = useState(true);
  const [rows, setRows] = useState<Block[]>([]);
  const [form, setForm] = useState<Form>(BLANK);
  const [vods, setVods] = useState<Record<number, Vod>>({});
  const [input, setInput] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  /* 首屏加载态：rows 初始 [] 会先渲染成空表，数据回来再突然填满 */
  const [loading, setLoading] = useState(true);
  const syncedFor = useRef('');

  // 组信息只认该 slot 的第一个 block（老插件也是这个规则）
  const block = rows.find((b) => b.slot === position) ?? null;
  const ids = block?.vod_ids ?? NO_IDS;

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ list: Block[] }>('home/blocks');
      const list = res.list ?? [];
      setRows(list);
      if (syncedFor.current !== position) {
        syncedFor.current = position;
        const hit = list.find((b) => b.slot === position);
        setForm(hit ? { title: hit.title, subtitle: hit.subtitle, status: hit.status } : BLANK);
      }
      setAuthed(true);
      setError('');
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(errorText(err, '专区块加载失败，请重试'));
    } finally {
      setLoading(false);
    }
  }, [position]);

  useEffect(() => { void load(); }, [load]);
  useAuthGuard(authed);

  // 片名批量取：只请求还没缓存的 id，失败保持 #id 占位
  useEffect(() => {
    const missing = (block?.vod_ids ?? NO_IDS).filter((id) => !vods[id]);
    if (missing.length === 0) return;
    void api
      .get<{ list: Vod[] }>(`vods?ids=${missing.join(',')}&limit=60`)
      .then((res) => {
        setVods((prev) => {
          const next = { ...prev };
          for (const v of res.list ?? []) next[v.vod_id] = v;
          return next;
        });
      })
      .catch(() => undefined); // 片名只是辅助显示，取不到不影响排序与移除
  }, [block, vods]);

  /** 整块回写：带上 block 的全部字段，只换 vod_ids。 */
  async function postIds(next: number[], message: string) {
    if (!block) return;
    setBusy(true);
    setError('');
    try {
      await api.post<{ id: number }>('home/blocks', { ...block, vod_ids: next });
      setNotice(message);
      await load();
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
        category_id: block?.category_id ?? 0,
        sort: block?.sort ?? 0,
        status: form.status,
        vod_ids: block?.vod_ids ?? NO_IDS,
      });
      setNotice('已保存组信息');
      await load();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  function addVods() {
    if (!block) {
      setError('该卡片位还没有专区，先填标题并保存组信息');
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

  const listRows: Row[] = ids.map((id, i) => ({
    id: String(id),
    vod_id: id,
    name: vods[id]?.vod_name || `#${id}`,
    order: i + 1,
  }));

  if (loading) return <PageSkeleton variant="split" />;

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
          {error ? <span className="truncate text-mini text-tomato">{error}</span> : null}
          {notice ? <span className="truncate text-mini text-success">{notice}</span> : null}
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
            <span className="flex-1" />
            <span className="text-kicker text-fg3">排序即客户端展示顺序</span>
          </div>

          <DataTable
            idKey="id"
            rows={listRows}
            empty={block ? '这个卡片位还没有影片' : '该卡片位还没有专区，先填标题并保存组信息'}
            columns={[
              { key: 'vod_id', label: '影片ID', width: 'w-20', numeric: true },
              { key: 'name', label: '片名', strong: true },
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

      <Toast text={notice} />
    </div>
  );
}
