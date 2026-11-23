/**
 * 横版海报补图：按片名从 TMDB 补 backdrop。
 *
 * 采集站只给竖版封面，客户端的横图位（详情页顶部、首页大卡）一直是空的。
 * 这一页是补图任务的开关与观测口：配置 key / 分类 / 频率，跑起来看日志。
 *
 * 接口：GET backdrop/status、POST backdrop/config、POST backdrop/run、POST backdrop/stop。
 * 轮询只打 status —— 一次就带回统计与日志尾，不用再开一条 log 增量接口。
 */
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { useToast } from '@/components/ui/Toast';
import { Tooltip } from '@/components/ui/Tooltip';
import { LogPanel, type LogLine } from './LogPanel';
import { SearchFixPanel } from './SearchFixPanel';

type Stats = { total: number; pending: number; done: number; nomatch: number; failed: number };

type Status = {
  running: boolean;
  has_key: boolean;
  key_masked: string;
  categories: number[];
  interval_ms: number;
  stats: Stats;
  log: LogLine[];
};

type Category = { id: number; name: string; parent_id?: number };

/** 表单只存运营改过的两项：key 留空即不改，间隔存字符串便于整段清空重填。 */
type Form = { api_key: string; interval: string };

const DEFAULT_INTERVAL = 1200;

/** 轮询不是用户操作：silent 让顶部进度条不动（见 api.ts 的注释）。 */
const SILENT = { silent: true } as const;

async function fetchStatus(): Promise<Status> {
  return api.get<Status>('backdrop/status', undefined, SILENT);
}

async function fetchCategories(): Promise<Category[]> {
  // 只用来给多选列名字；取不到也不影响保存（存下去的是 id）
  const res = await api.get<{ list: Category[] }>('categories');
  return res.list ?? [];
}

/** 缩进档位：分类最多四层，再深也看不出层级，一律按最深一档排。 */
const INDENT = ['', 'pl-3', 'pl-6', 'pl-9'] as const;

/**
 * flatten 把平铺分类铺成「父在前、子在紧后」的顺序，缩进由 depth 决定。
 *
 * 分类接口给的是 parent_id 平铺表（同 CategorySelect 的用法），
 * 这里不递归渲染组件：多选列表要的是顺序，不是树形结构。
 */
function flatten(cats: Category[]): { id: number; name: string; depth: number }[] {
  const known = new Set(cats.map((c) => c.id));
  const children = new Map<number, Category[]>();
  const roots: Category[] = [];
  for (const c of cats) {
    // 父分类不在列表里（被删过或按权限过滤过）就当顶级，否则这一支永远选不到
    const parent = c.parent_id && known.has(c.parent_id) ? c.parent_id : 0;
    if (parent === 0) {
      roots.push(c);
    } else {
      children.set(parent, [...(children.get(parent) ?? []), c]);
    }
  }
  const out: { id: number; name: string; depth: number }[] = [];
  const walk = (list: Category[], depth: number) => {
    for (const c of list) {
      out.push({ id: c.id, name: c.name, depth });
      walk(children.get(c.id) ?? [], depth + 1);
    }
  };
  walk(roots, 0);
  return out;
}

/** intOf 容忍空串与小数：输入框里什么都可能被粘进来。 */
function intOf(raw: string, fallback: number): number {
  const n = Number(raw.trim());
  return Number.isFinite(n) && n > 0 ? Math.trunc(n) : fallback;
}

export function BackdropPage() {
  const [authed, setAuthed] = useState(true);
  const toast = useToast();

  /*
   * 只在跑的时候轮一次：空闲时每 2 秒打一次没人看，日志本身也不会变。
   * 卸载即停由 react-query 负责，不用再手写 setInterval + clearInterval。
   */
  const status = useQuery({
    queryKey: ['backdrop'],
    queryFn: fetchStatus,
    refetchInterval: (q) => (q.state.data?.running ? 2_000 : false),
    meta: { silent: true },
  });
  const cats = useQuery({ queryKey: ['backdrop', 'categories'], queryFn: fetchCategories });

  const [form, setForm] = useState<Form>({ api_key: '', interval: String(DEFAULT_INTERVAL) });
  const [picked, setPicked] = useState<number[]>([]);
  const [busy, setBusy] = useState(false);
  /*
   * 首次拿到后端配置后灌一次表单；之后轮询不再覆盖，
   * 否则运营改到一半会被 2 秒一轮的响应刷回旧值。
   */
  const [seeded, setSeeded] = useState(false);

  useEffect(() => {
    const data = status.data;
    if (!data || seeded) return;
    setPicked(data.categories ?? []);
    setForm((f) => ({ ...f, interval: String(data.interval_ms || DEFAULT_INTERVAL) }));
    setSeeded(true);
  }, [status.data, seeded]);

  const error = status.error;
  useEffect(() => {
    if (error instanceof AuthError) setAuthed(false);
    else if (error) toast.error(errorText(error, '读取补图状态失败'));
  }, [error, toast]);

  useAuthGuard(authed);

  const tree = useMemo(() => flatten(cats.data ?? []), [cats.data]);
  const data = status.data;
  const running = data?.running ?? false;
  const stats = data?.stats;
  // 存过 key 就够用；没存过又没填，跑起来第一步就会失败
  const noKey = !data?.has_key && form.api_key.trim() === '';

  function toggle(id: number) {
    setPicked((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  async function save() {
    setBusy(true);
    try {
      const body: { api_key?: string; categories: number[]; interval_ms: number } = {
        categories: picked,
        interval_ms: intOf(form.interval, DEFAULT_INTERVAL),
      };
      // 留空 = 不修改：空串打过去会把已保存的 key 抹掉
      const key = form.api_key.trim();
      if (key) body.api_key = key;
      await api.post<{ ok: true }>('backdrop/config', body);
      setForm((f) => ({ ...f, api_key: '' }));
      toast.success('配置已保存');
      await status.refetch();
    } catch (err) {
      toast.error(errorText(err, '保存失败'));
    } finally {
      setBusy(false);
    }
  }

  async function toggleRun() {
    setBusy(true);
    try {
      if (running) {
        await api.post<{ running: false }>('backdrop/stop', {});
        toast.info('已停止补图');
      } else {
        await api.post<{ running: true }>('backdrop/run', {});
        toast.success('已开始补图');
      }
      // 立刻拉一次让按钮与统计跟上；之后的推进交给 2 秒轮询
      await status.refetch();
    } catch (err) {
      toast.error(errorText(err, running ? '停止失败' : '开始失败'));
    } finally {
      setBusy(false);
    }
  }

  /** 把「无匹配」退回「待补」：改过匹配规则后靠它让旧判定失效。 */
  async function resetNomatch() {
    setBusy(true);
    try {
      const res = await api.post<{ reset: number }>('backdrop/reset', { state: 2 });
      if (res.reset > 0) toast.success(`已重置 ${res.reset} 条为待补`);
      else toast.info('没有可重置的条目');
      await status.refetch();
    } catch (err) {
      toast.error(errorText(err, '重置失败'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <section className="pane min-h-0">
        <div className="pane-head">
          <div className="flex min-w-0 flex-col gap-0.5">
            <b className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">Content / backdrop</b>
            <h2 className="truncate text-sm font-semibold tracking-tight text-fg">横版海报补图</h2>
          </div>
          <span className="flex-1" />
          <span className="min-w-0 max-w-md truncate text-kicker text-fg3">
            采集站不提供横图，这里按片名从 TMDB 补。
          </span>
          <RunPill running={running} />
        </div>

        <div className="pane-body">
          <div className="flex flex-col">
            <section className="flex flex-col gap-3 border-b border-soft p-4">
              <SectionHead title="配置" note={data?.has_key ? 'Key 已配置，留空即不改动' : '还没有配置 API Key'} />
              <div className="grid grid-cols-1 gap-x-6 gap-y-3 xl:grid-cols-3">
                <Field
                  label="API Key"
                  hint={data?.has_key ? `已保存 ${data.key_masked}` : 'TMDB v3 key，留空表示不修改'}
                >
                  <input
                    className="ctl"
                    type="password"
                    autoComplete="off"
                    placeholder={data?.has_key ? data.key_masked : '粘贴 TMDB v3 API Key'}
                    value={form.api_key}
                    onChange={(e) => setForm((f) => ({ ...f, api_key: e.target.value }))}
                  />
                </Field>
                <Field label="请求间隔（毫秒）" hint="50 次/分钟是 TMDB 免费档上限">
                  <input
                    className="ctl"
                    inputMode="numeric"
                    value={form.interval}
                    onChange={(e) => setForm((f) => ({ ...f, interval: e.target.value }))}
                  />
                </Field>
                <Field label="单独补" hint="搜片名，对单条立即补，不用等自动队列">
                  <SearchFixPanel onDone={() => void status.refetch()} />
                </Field>
              </div>

              <FieldGroup label={`补图分类（已选 ${picked.length}）`} hint="不选表示后端按自己保存的列表跑">
                <div className="max-h-64 overflow-auto rounded-control border border-line/40 p-1.5">
                  {tree.length === 0 ? (
                    <p className="px-1.5 py-3 text-center text-kicker text-fg3">
                      {cats.isLoading ? '加载中…' : '没有取到分类'}
                    </p>
                  ) : (
                    tree.map((c) => (
                      <label
                        key={c.id}
                        className={`flex cursor-pointer items-center gap-2 rounded-tiny py-1 pr-1.5 text-mini text-fg2 hover:bg-tile2 ${
                          INDENT[Math.min(c.depth, INDENT.length - 1)] ?? ''
                        }`}
                      >
                        <input
                          type="checkbox"
                          className="accent-lime"
                          checked={picked.includes(c.id)}
                          onChange={() => toggle(c.id)}
                        />
                        <span className="min-w-0 flex-1 truncate">{c.name}</span>
                        <span className="shrink-0 font-mono text-kicker text-fg3">{c.id}</span>
                      </label>
                    ))
                  )}
                </div>
              </FieldGroup>
            </section>


            {/* 第二块：操作与状态 */}
            <section className="flex flex-col gap-3 border-b border-soft p-4">
              <div className="flex flex-wrap items-center gap-2">
                <SectionHead title="操作与状态" />
                <span className="flex-1" />
                <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => void save()}>
                  保存配置
                </button>
                {running ? (
                  <button type="button" className="btn btn-danger" disabled={busy} onClick={() => void toggleRun()}>
                    停止补图
                  </button>
                ) : (
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={busy || noKey}
                    onClick={() => void toggleRun()}
                  >
                    开始补图
                  </button>
                )}
                {/*
                  重置的语义必须写全：把「无匹配 / 失败」的片退回「待补」，
                  下一轮按当前规则重新搜。改过匹配规则时靠它让旧判定失效。
                */}
                <button
                  type="button"
                  className="btn btn-ghost"
                  disabled={busy || (stats?.nomatch ?? 0) === 0}
                  title="把「无匹配」的片退回待补，下一轮按当前规则重新搜；改过匹配规则后用"
                  onClick={() => void resetNomatch()}
                >
                  重置无匹配
                </button>
              </div>
              {noKey ? <p className="text-kicker text-fg3">先填 API Key 再开始。</p> : null}

              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-5">
                <Stat label="总片数" value={stats?.total ?? 0} />
                <Stat label="待补" value={stats?.pending ?? 0} tone="pending" />
                <Stat label="已补" value={stats?.done ?? 0} tone="good" />
                <Stat label="无匹配" value={stats?.nomatch ?? 0} tone="mute" />
                <Stat label="失败" value={stats?.failed ?? 0} tone={(stats?.failed ?? 0) > 0 ? 'bad' : 'mute'} />
              </div>
            </section>

            {/* 第三块：日志 */}
            <section className="flex flex-col gap-2 p-4">
              <SectionHead title="日志" note={running ? '运行中每 2 秒刷新' : '未运行时不轮询'} />
              <LogPanel lines={data?.log ?? []} running={running} />
            </section>
          </div>
        </div>

        <div className="pane-foot">
          <span className="truncate text-kicker text-fg3">
            {data?.has_key ? `Key ${data.key_masked}` : '未配置 Key'}
          </span>
          <span className="flex-1" />
          <span className="shrink-0 font-mono text-kicker text-fg3">
            间隔 {data?.interval_ms ?? DEFAULT_INTERVAL} ms
          </span>
          {/* 只重拉一次状态与统计，不重置任何数据——重置走上面的「重置无匹配」 */}
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            title="重新拉取一次状态和统计"
            onClick={() => void status.refetch()}
          >
            刷新状态
          </button>
        </div>
      </section>
    </div>
  );
}

/** 运行状态胶囊：底色走 soft，在面板头与表单区两块不同底色上都看得见。 */
function RunPill({ running }: { running: boolean }) {
  return (
    <span
      className={`shrink-0 rounded-chip bg-soft px-1.5 py-0.5 text-kicker font-semibold ${
        running ? 'text-lime' : 'text-fg3'
      }`}
    >
      {running ? '运行中' : '已停止'}
    </span>
  );
}

/** 分区标题：与设置页的分组标题同一档字重，页面里一眼能分出三段。 */
function SectionHead({ title, note }: { title: string; note?: string }) {
  return (
    <div className="flex min-w-0 flex-wrap items-baseline gap-2">
      <h3 className="text-sm font-bold tracking-tight text-fg">{title}</h3>
      {note ? <span className="min-w-0 truncate text-kicker text-fg3">{note}</span> : null}
    </div>
  );
}

/** 统计块：数字等宽 + 右对齐，扫一眼就能比大小。 */
function Stat({ label, value, tone }: { label: string; value: number; tone?: 'good' | 'bad' | 'mute' | 'pending' }) {
  const color =
    tone === 'good'
      ? 'text-success'
      : tone === 'bad'
        ? 'text-tomato'
        : tone === 'pending'
          ? 'text-lime'
          : tone === 'mute'
            ? 'text-fg3'
            : 'text-fg';
  return (
    <div className="rounded-control bg-tile2 px-3 py-2">
      <div className="truncate font-mono text-kicker uppercase tracking-[0.18em] text-fg3">{label}</div>
      <div className={`mt-1 font-mono text-lg font-semibold tabular-nums ${color}`}>{value}</div>
    </div>
  );
}

type FieldProps = { label: string; hint?: string; children: ReactNode };

/** 表单行：标签在上、控件统一高度，与其它后台页保持一套节奏。 */
function Field({ label, hint, children }: FieldProps) {
  return (
    <label className="flex flex-col gap-1.5">
      <FieldHead label={label} hint={hint} />
      {children}
    </label>
  );
}

/** 多选列表不是单个控件，用 div 包：label 里再嵌 label，点分类会连带触发外层。 */
function FieldGroup({ label, hint, children }: FieldProps) {
  return (
    <div className="flex flex-col gap-1.5">
      <FieldHead label={label} hint={hint} />
      {children}
    </div>
  );
}

function FieldHead({ label, hint }: { label: string; hint?: string }) {
  return (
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
  );
}
