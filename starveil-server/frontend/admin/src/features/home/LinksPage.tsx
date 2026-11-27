/**
 * 快捷入口：左侧列表（背景缩略图 + 标题 + 跳转目标）+ 右侧编辑面板。
 *
 * 接口：GET home/links、POST home/links、DELETE home/links/{id}。
 * target_type 决定客户端往哪跳：url 外链 / vod 影片详情 / topic 专题 / live 直播 /
 * second 旧插件的专题列表页（历史值名保留）。icon 不在表单露出，保存时原样回传。
 */
import { useEffect, useState, type ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { VodPicker } from '@/components/ui/VodPicker';
import { Select } from '@/components/ui/Select';
import { ImageField } from '@/features/settings/ImageField';
import { CategorySelect } from './CategorySelect';
import { coverOf } from './compose/model';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

type Link = {
  id: number; title: string; subtitle: string; bg: string; icon: string;
  target_type: string; target_id: number; url: string; category_id: number; sort: number; status: string;
};

const EMPTY_LINKS: Link[] = [];

/** 表单里的数字一律存字符串：清空输入框时不会被 0 顶回去。 */
type Form = {
  id: number; title: string; subtitle: string; bg: string; icon: string;
  target_type: string; target_id: string; url: string; category_id: string; sort: string; status: string;
};

const TARGETS = [
  { value: 'url', label: '外链地址' },
  { value: 'vod', label: '影片' },
  { value: 'topic', label: '专题' },
  { value: 'live', label: '直播' },
  { value: 'second', label: '专题列表' },
];
const STATUSES = [
  { value: 'published', label: '已发布' },
  { value: 'draft', label: '草稿' },
  { value: 'offline', label: '已下线' },
];
const STATUS_TEXT: Record<string, string> = { published: '已发布', draft: '草稿', offline: '已下线' };

function intOf(raw: string): number {
  const n = Number(raw.trim());
  return Number.isFinite(n) ? Math.trunc(n) : 0;
}

const BLANK: Form = {
  id: 0, title: '', subtitle: '', bg: '', icon: '',
  target_type: 'url', target_id: '0', url: '', category_id: '0', sort: '0', status: 'published',
};

function toForm(l: Link): Form {
  return {
    id: l.id, title: l.title, subtitle: l.subtitle, bg: l.bg, icon: l.icon, target_type: l.target_type,
    target_id: String(l.target_id), url: l.url, category_id: String(l.category_id),
    sort: String(l.sort), status: l.status,
  };
}

/** 列表右侧显示的跳转目标：外链直接给地址，其余给「类型 #id」。 */
function jumpOf(l: Link): string {
  return l.target_type === 'url' ? l.url || '—' : `${l.target_type} #${l.target_id}`;
}

export function LinksPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [form, setForm] = useState<Form>(BLANK);
  const [confirm, setConfirm] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);
  // 选片面板：跳转类型是「影片」时用来挑 target_id
  const [picking, setPicking] = useState(false);

  const linksQuery = useQuery({
    queryKey: ['home', 'links'],
    queryFn: async () => (await api.get<{ list: Link[] }>('home/links')).list ?? EMPTY_LINKS,
  });

  useEffect(() => {
    if (linksQuery.isSuccess) setAuthed(true);
  }, [linksQuery.isSuccess]);

  useEffect(() => {
    if (!linksQuery.error) return;
    if (linksQuery.error instanceof AuthError) setAuthed(false);
    else setError(errorText(linksQuery.error, '入口加载失败，请重试'));
  }, [linksQuery.error]);

  useAuthGuard(authed);

  const rows = linksQuery.data ?? EMPTY_LINKS;
  const reloadLinks = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['home', 'links'] }),
    queryClient.invalidateQueries({ queryKey: ['compose'] }),
  ]);

  function pick(l: Link) {
    setForm(toForm(l));
    setConfirm(false);
    setError('');
    setNotice(`正在编辑「${l.title}」`);
  }

  function edit<K extends keyof Form>(key: K, value: Form[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
  }

  /**
   * fillFromVod 当跳转类型是 vod 时，按目标 id 回填背景图与标题。
   * 与插件一致：「填了影片 id，名称/海报自动取」，已填的内容不覆盖。
   */
  async function fillFromVod(explicitID?: number) {
    if (form.target_type !== 'vod') return;
    const id = explicitID ?? intOf(form.target_id);
    if (!id) return;
    try {
      const res = await api.get<{
        list: { vod_id: number; vod_name: string; vod_pic?: string; vod_pic_slide?: string }[];
      }>(`vods?ids=${id}&limit=1`);
      const vod = (res.list ?? [])[0];
      if (!vod) {
        setError(`片库里没有 id=${id} 的影片`);
        return;
      }
      setForm((prev) => ({
        ...prev,
        // 快捷入口卡是 16:9（Web aspect-video / App LINK_RATIO），走横图。
        bg: prev.bg.trim() || coverOf(vod, 'landscape'),
        title: prev.title.trim() || vod.vod_name,
      }));
      setNotice(`已按影片 #${id} 填入背景图`);
    } catch (err) {
      setError(errorText(err, '取影片失败，请重试'));
    }
  }

  async function save() {
    const problem = !form.title.trim() ? '标题不能为空'
      : form.target_type === 'url' ? (form.url.trim() ? '' : '外链必须填地址')
      : form.target_type !== 'second' && intOf(form.target_id) <= 0 ? '该目标类型必须填目标 id'
      : '';
    if (problem) {
      setError(problem);
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ id: number }>('home/links', {
        ...form,
        title: form.title.trim(), subtitle: form.subtitle.trim(), bg: form.bg.trim(), url: form.url.trim(),
        target_id: intOf(form.target_id), category_id: intOf(form.category_id), sort: intOf(form.sort),
      });
      setForm((prev) => ({ ...prev, id: res.id }));
      setNotice('已保存');
      await reloadLinks();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (form.id <= 0) return;
    setBusy(true);
    setError('');
    try {
      await api.del(`home/links/${form.id}`);
      setForm(BLANK);
      setConfirm(false);
      setNotice('已删除');
      await reloadLinks();
    } catch (err) {
      setError(errorText(err, '删除失败，请重试'));
    } finally {
      setBusy(false);
    }
  }


  return (
    <div className="workbench with-list">
      <section className="pane">
        <div className="pane-head">
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">入口 / links</b>
            <h2 className="truncate text-sm font-semibold tracking-tight text-fg">快捷入口</h2>
          </div>
          <span className="badge">{rows.length}</span>
          <span className="flex-1" />
        </div>

        <div className="pane-body">
          <div className="flex flex-col gap-0.5 p-2">
            {rows.map((l) => (
              <button
                key={l.id}
                type="button"
                onClick={() => pick(l)}
                className={`flex items-center gap-2 rounded-control px-2 py-2 text-left transition-colors hover:bg-tile2 ${
                  form.id === l.id ? 'bg-tile2' : ''}`}
              >
                <Thumb src={l.bg} label={l.title} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-mini font-semibold text-fg">{l.title || '未命名'}</span>
                  <span className="block truncate text-kicker text-fg3">{l.subtitle || '—'}</span>
                </span>
                <span className="w-28 shrink-0 truncate text-right font-mono text-kicker text-fg3">{jumpOf(l)}</span>
                <span className="w-14 shrink-0 truncate text-right font-mono text-kicker text-fg3">分类 {l.category_id}</span>
                <StatusPill status={l.status} />
              </button>
            ))}
            {rows.length === 0 ? <p className="empty">还没有快捷入口</p> : null}
          </div>
        </div>

        <div className="pane-foot">
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => {
              setForm(BLANK);
              setConfirm(false);
              setError('');
              setNotice('新增入口：填好标题与跳转目标后保存');
            }}
          >
            新增
          </button>
          <span className="text-kicker text-fg3">没有 bg 时用纯色块占位</span>
        </div>
      </section>

      <SplitHandle target="list" />

      <section className="pane">
        <div className="pane-head">
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">
              {form.id > 0 ? `编辑 #${form.id}` : '新增入口'}
            </b>
            <h3 className="truncate text-sm font-semibold tracking-tight text-fg">{form.title || '未命名入口'}</h3>
          </div>
          <span className="flex-1" />
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
            {busy ? '保存中…' : '保存'}
          </button>
        </div>

        <div className="pane-body">
          <div className="grid grid-cols-2 gap-3 p-4">
            <Field label="标题">
              <input className="ctl" value={form.title} onChange={(e) => edit('title', e.target.value)} />
            </Field>
            <Field label="副标题">
              <input className="ctl" value={form.subtitle} onChange={(e) => edit('subtitle', e.target.value)} />
            </Field>
            <Field label="背景图" hint="bg">
              <ImageField value={form.bg} onChange={(v) => edit('bg', v)} ariaLabel="背景图" />
            </Field>
            <Field label="跳转地址" hint="target_type = url 时必填">
              <input className="ctl" value={form.url} onChange={(e) => edit('url', e.target.value)} />
            </Field>
            <Field label="目标类型" hint="target_type">
              <Select value={form.target_type} options={TARGETS} onChange={(v) => edit('target_type', v)} ariaLabel="目标类型" />
            </Field>
            <Field label="目标 id" hint="target_type = vod 时自动取海报">
              <div className="flex items-center gap-2">
                <input
                  className="ctl flex-1"
                  inputMode="numeric"
                  value={form.target_id}
                  onChange={(e) => edit('target_id', e.target.value)}
                  onBlur={() => void fillFromVod()}
                />
                <button type="button" className="row-act shrink-0" onClick={() => void fillFromVod()}>
                  取海报
                </button>
                {/* 只有目标类型是影片时才有得选；专题/直播的 id 靠对应页面查 */}
                {form.target_type === 'vod' ? (
                  <button type="button" className="row-act shrink-0 whitespace-nowrap" onClick={() => setPicking(true)}>
                    选片
                  </button>
                ) : null}
              </div>
            </Field>
            <Field label="分类" hint="0 = 首页/全局；分类位只对 App 对应 Tab 生效">
              <CategorySelect value={form.category_id} onChange={(v) => edit('category_id', v)} />
            </Field>
            <Field label="排序" hint="小的在前">
              <input className="ctl" inputMode="numeric" value={form.sort} onChange={(e) => edit('sort', e.target.value)} />
            </Field>
            <Field label="状态">
              <Select value={form.status} options={STATUSES} onChange={(v) => edit('status', v)} ariaLabel="状态" />
            </Field>
          </div>
        </div>

        <div className="pane-foot">
          {form.id > 0 ? (
            confirm ? (
              <button type="button" className="btn btn-danger" disabled={busy} onClick={() => void remove()}>
                确认删除
              </button>
            ) : (
              <button type="button" className="row-act row-act-danger" onClick={() => setConfirm(true)}>
                删除
              </button>
            )
          ) : (
            <span className="text-kicker text-fg3">新增模式：保存后写入 home_link 表</span>
          )}
          <span className="flex-1" />
          <span className="text-kicker text-fg3">只有 url 用地址，其余都用目标 id</span>
        </div>

      <VodPicker
        open={picking}
        onClose={() => setPicking(false)}
        onPick={(v) => {
          setPicking(false);
          edit('target_id', String(v.vod_id));
          void fillFromVod(v.vod_id);
        }}
      />
      </section>

    </div>
  );
}

/** 背景缩略图：没填 bg 或图片挂了都退回色块，列表不能出现破图。 */
function Thumb({ src, label }: { src: string; label: string }) {
  const [ok, setOk] = useState(true);
  if (!src || !ok) return <span className="h-9 w-14 shrink-0 rounded-tiny bg-tile2" />;
  return (
    <img src={src} alt={label} onError={() => setOk(false)} className="h-9 w-14 shrink-0 rounded-tiny bg-tile2 object-cover" />
  );
}

/** 表单行：标签在上、控件统一高度，与其它后台页保持一套节奏。 */
function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-mini text-fg3">
        {label}
        {hint ? <em className="ml-1 not-italic text-kicker text-fg3">{hint}</em> : null}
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
