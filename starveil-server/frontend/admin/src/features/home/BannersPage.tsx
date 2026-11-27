/**
 * 首页轮播：左侧列表 + 右侧编辑面板。
 *
 * 接口：GET home/banners、POST home/banners、DELETE home/banners/{id}；
 * 顶部分类下拉取 GET categories（0 = 首页，其余是分类页轮播）。
 * style 不在表单露出，但保存时原样回传，避免把库里已有的值写空。
 */
import { useEffect, useState, type ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { VodPicker } from '@/components/ui/VodPicker';
import { Select } from '@/components/ui/Select';
import { ImageField } from '@/features/settings/ImageField';
import { coverOf } from './compose/model';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { useCategoriesLite, type CategoryItem } from '@/lib/use-categories';

type Banner = {
  id: number; title: string; subtitle: string; pic: string; vod_id: number;
  url: string; style: string; category_id: number; sort: number; status: string;
};

const EMPTY_BANNERS: Banner[] = [];
const EMPTY_CATS: CategoryItem[] = [];

/** 表单里的数字一律存字符串：清空输入框时不会被 0 顶回去。 */
type Form = {
  id: number; title: string; subtitle: string; pic: string; vod_id: string;
  url: string; style: string; category_id: string; sort: string; status: string;
};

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

/**
 * 副标题字段是 VARCHAR(200)；简介通常远长于它。
 * 统一压成单行、按字符截断，并用省略号收尾，避免保存时撞 DB 的 1406。
 */
function subtitleFromBlurb(raw: string): string {
  const text = raw.replace(/\s+/g, ' ').trim();
  const chars = Array.from(text);
  return chars.length > 200 ? `${chars.slice(0, 199).join('')}…` : text;
}

function blankForm(categoryID: string): Form {
  return {
    id: 0, title: '', subtitle: '', pic: '', vod_id: '0', url: '', style: '',
    category_id: categoryID || '0', sort: '0', status: 'published',
  };
}

function toForm(b: Banner): Form {
  return {
    id: b.id, title: b.title, subtitle: b.subtitle, pic: b.pic, vod_id: String(b.vod_id),
    url: b.url, style: b.style, category_id: String(b.category_id), sort: String(b.sort), status: b.status,
  };
}

export function BannersPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [cat, setCat] = useState('');
  const [form, setForm] = useState<Form>(() => blankForm(''));
  const [confirm, setConfirm] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);
  // 选片面板：不用先记 vod_id 再回来贴
  const [picking, setPicking] = useState(false);

  const bannersQuery = useQuery({
    queryKey: ['home', 'banners'],
    queryFn: async () => (await api.get<{ list: Banner[] }>('home/banners')).list ?? EMPTY_BANNERS,
  });
  const catsQuery = useCategoriesLite();

  useEffect(() => {
    if (bannersQuery.isSuccess) setAuthed(true);
  }, [bannersQuery.isSuccess]);

  useEffect(() => {
    if (!bannersQuery.error) return;
    if (bannersQuery.error instanceof AuthError) setAuthed(false);
    else setError(errorText(bannersQuery.error, '轮播加载失败，请重试'));
  }, [bannersQuery.error]);

  useAuthGuard(authed);

  const rows = bannersQuery.data ?? EMPTY_BANNERS;
  const cats = catsQuery.data ?? EMPTY_CATS;
  const invalidateBanners = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['home', 'banners'] }),
    queryClient.invalidateQueries({ queryKey: ['compose'] }),
  ]);

  // 服务端不按分类过滤（后台要看到含草稿的全部行），筛选放在前端
  const visible = cat === '' ? rows : rows.filter((b) => String(b.category_id) === cat);
  /*
   * 只列父分类：App 的分类 tab 用的是顶级分类（mac_vod 的 type_pid = 0），
   * 子分类不会单独成页，配在子分类上的轮播客户端永远取不到。
   */
  const parentCats = cats.filter((c) => !c.parent_id);
  const catOptions = [
    { value: '0', label: '首页' },
    ...parentCats.map((c) => ({ value: String(c.id), label: c.name })),
  ];
  const filterOptions = [{ value: '', label: '全部分类' }, ...catOptions];

  function pick(b: Banner) {
    setForm(toForm(b));
    setConfirm(false);
    setError('');
    setNotice(`正在编辑「${b.title}」`);
  }

  function edit<K extends keyof Form>(key: K, value: Form[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
  }

  /**
   * fillFromVod 按影片 id 回填海报、标题与副标题。
   *
   * 插件里这栏的说明就是「填了走详情（名称/简介/海报自动取）」；
   * 海报、标题、副标题留空时自动补，已经填过的不覆盖，免得冲掉运营手填内容。
   * 简介原文完整入库，前台 hero 副标题做单行省略，和 App 的 maxLines=1 一致。
   */
  async function fillFromVod(explicitID?: number) {
    const id = explicitID ?? intOf(form.vod_id);
    if (!id) return;
    try {
      const res = await api.get<{
        list: { vod_id: number; vod_name: string; vod_pic?: string; vod_pic_slide?: string; vod_blurb?: string }[];
      }>(`vods?ids=${id}&limit=1`);
      const vod = (res.list ?? [])[0];
      if (!vod) {
        setError(`片库里没有 id=${id} 的影片`);
        return;
      }
      setForm((prev) => ({
        ...prev,
        // 轮播是横幅：横图优先，没有横图退回竖图（cover 裁中间）。
        pic: prev.pic.trim() || coverOf(vod, 'landscape'),
        title: prev.title.trim() || vod.vod_name,
        subtitle: prev.subtitle.trim() || subtitleFromBlurb(vod.vod_blurb ?? ''),
      }));
      setNotice(`已按影片 #${id} 填入海报、标题与简介`);
    } catch (err) {
      setError(errorText(err, '取影片失败，请重试'));
    }
  }

  async function save() {
    if (!form.title.trim()) {
      setError('标题不能为空');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ id: number }>('home/banners', {
        ...form,
        title: form.title.trim(),
        subtitle: subtitleFromBlurb(form.subtitle),
        pic: form.pic.trim(),
        url: form.url.trim(),
        vod_id: intOf(form.vod_id), category_id: intOf(form.category_id), sort: intOf(form.sort),
      });
      setForm((prev) => ({ ...prev, id: res.id }));
      setNotice('已保存');
      await invalidateBanners();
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
      await api.del(`home/banners/${form.id}`);
      setForm(blankForm(cat));
      setConfirm(false);
      setNotice('已删除');
      await invalidateBanners();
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
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">轮播 / banners</b>
            <h2 className="truncate text-sm font-semibold tracking-tight text-fg">首页轮播</h2>
          </div>
          <span className="badge">{visible.length}</span>
          <span className="flex-1" />
          <Select
            className="w-32" value={cat} options={filterOptions} onChange={setCat} ariaLabel="按分类筛选"
          />
        </div>

        <div className="pane-body">
          <div className="flex flex-col gap-0.5 p-2">
            {visible.map((b) => (
              <button
                key={b.id}
                type="button"
                onClick={() => pick(b)}
                className={`flex items-center gap-2 rounded-control px-2.5 py-2 text-left transition-colors hover:bg-tile2 ${
                  form.id === b.id ? 'bg-tile2' : ''
                }`}
              >
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-mini font-semibold text-fg">{b.title || '未命名'}</span>
                  <span className="block truncate text-kicker text-fg3">{b.subtitle || b.pic || `#${b.id}`}</span>
                </span>
                <StatusPill status={b.status} />
                <span className="w-7 shrink-0 text-right font-mono text-kicker text-fg3">{b.sort}</span>
              </button>
            ))}
            {visible.length === 0 ? <p className="empty">该分类下还没有轮播</p> : null}
          </div>
        </div>

        <div className="pane-foot">
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => {
              setForm(blankForm(cat));
              setConfirm(false);
              setError('');
              setNotice('新增轮播：填好标题后保存');
            }}
          >
            新增
          </button>
          <span className="text-kicker text-fg3">排序小的在前；状态非 published 客户端不展示</span>
        </div>
      </section>

      <SplitHandle target="list" />

      <section className="pane">
        <div className="pane-head">
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">
              {form.id > 0 ? `编辑 #${form.id}` : '新增轮播'}
            </b>
            <h3 className="truncate text-sm font-semibold tracking-tight text-fg">{form.title || '未命名轮播'}</h3>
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
              <input
                className="ctl"
                maxLength={200}
                value={form.subtitle}
                onChange={(e) => edit('subtitle', e.target.value)}
              />
            </Field>
            <Field label="封面图" hint="pic">
              <ImageField value={form.pic} onChange={(v) => edit('pic', v)} ariaLabel="封面图" />
            </Field>
            <Field label="排序" hint="小的在前">
              <input className="ctl" inputMode="numeric" value={form.sort} onChange={(e) => edit('sort', e.target.value)} />
            </Field>
            <Field label="跳转影片" hint="vod_id · 自动取海报/标题/简介">
              <div className="flex items-center gap-2">
                <input
                  className="ctl flex-1"
                  inputMode="numeric"
                  value={form.vod_id}
                  onChange={(e) => edit('vod_id', e.target.value)}
                  onBlur={() => void fillFromVod()}
                />
                <button
                  type="button"
                  className="btn btn-ghost h-(--sf-control-height) shrink-0 px-3 text-mini"
                  onClick={() => void fillFromVod()}
                >
                  取海报
                </button>
                <button
                  type="button"
                  className="btn btn-ghost h-(--sf-control-height) shrink-0 px-3 text-mini"
                  onClick={() => setPicking(true)}
                >
                  选片
                </button>
              </div>
            </Field>
            <Field label="跳转地址" hint="url">
              <input className="ctl" value={form.url} onChange={(e) => edit('url', e.target.value)} />
            </Field>
            <Field label="分类" hint="0 = 首页">
              <Select value={form.category_id} options={catOptions} onChange={(v) => edit('category_id', v)} ariaLabel="分类" />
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
            <span className="text-kicker text-fg3">新增模式：保存后写入 banner 表</span>
          )}
          <span className="flex-1" />
          <span className="text-kicker text-fg3">vod_id 填了优先跳详情，否则跳 url</span>
        </div>

      <VodPicker
        open={picking}
        onClose={() => setPicking(false)}
        onPick={(v) => {
          setPicking(false);
          edit('vod_id', String(v.vod_id));
          // 选完顺手把海报/标题/简介补上，省一次点「取海报」
          void fillFromVod(v.vod_id);
        }}
      />
      </section>

    </div>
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
