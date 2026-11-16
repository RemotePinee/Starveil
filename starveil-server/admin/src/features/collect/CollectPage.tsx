import { useCallback, useEffect, useState } from 'react';
import { Select } from '@/components/ui/Select';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { PageSkeleton } from '@/components/ui/PageSkeleton';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { BindPanel } from './BindPanel';

type LastJob = {
  id?: string;
  source?: string;
  pages?: number;
  imported?: number;
  attempts?: number;
  at?: string;
  error?: string;
};

type Status = { enabled: boolean; queued?: number; dead?: number; last?: LastJob };
type Source = { id: number; name: string; api_url: string; status: string };
type JobRow = {
  id: number;
  source_url: string;
  pages: number;
  imported: number;
  attempts: number;
  status: string;
  error: string;
  started_at: string;
};

/** 采集页：队列状态 + 入队 + 最近一次任务结果，全部走真接口。 */
export function CollectPage() {
  const [authed, setAuthed] = useState(true);
  const [status, setStatus] = useState<Status>({ enabled: false });
  const [sources, setSources] = useState<Source[]>([]);
  const [jobs, setJobs] = useState<JobRow[]>([]);
  const [sourceID, setSourceID] = useState('');
  const [source, setSource] = useState('');
  const [pages, setPages] = useState('1');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  /* 首屏加载态：没有它的话列表初始 [] 会先渲染成空表，数据回来再突然填满 */
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      const [res, src, jobRes] = await Promise.all([
        api.get<Status>('collect/status'),
        api.get<{ list: Source[] }>('collect/sources'),
        api.get<{ list: JobRow[] }>('collect/jobs?limit=10'),
      ]);
      setStatus(res);
      setSources(src.list ?? []);
      setJobs(jobRes.list ?? []);
      setAuthed(true);
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(errorText(err, '加载失败，请重试'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    // 队列在处理中会变化，5 秒轮询一次；页面隐藏时停轮询省资源
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') void load();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [load]);

  async function enqueue() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('collect/enqueue', {
        source_id: sourceID ? Number(sourceID) : 0,
        source_url: source.trim(),
        pages: Number(pages) || 1,
      });
      setNotice('已入队，worker 会在后台处理');
      await load();
    } catch (err) {
      setError(errorText(err, '入队失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  useAuthGuard(authed);

  if (loading) return <PageSkeleton variant="split" />;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-0 overflow-hidden">
      {/* 上半：队列 + 新建采集；下半：分类绑定（对齐苹果 CMS 的 bind.php） */}
      <div className="workbench with-side min-h-0 flex-1">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">采集队列</h2>
          <span className={`badge ${status.enabled ? 'badge-ok' : 'badge-warn'}`}>
            {status.enabled ? '运行中' : '未配置 Redis'}
          </span>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
        </div>

        <div className="pane-body">
          <div className="grid grid-cols-1 gap-3 p-4 sm:grid-cols-3">
            <Stat label="排队中" value={status.queued ?? 0} />
            <Stat label="死信" value={status.dead ?? 0} warn={(status.dead ?? 0) > 0} />
            <Stat label="最近入库" value={status.last?.imported ?? 0} />
          </div>

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">最近一次任务</h3>
            {status.last ? (
              <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-2">
                <Row k="任务 id" v={status.last.id ?? '—'} />
                <Row k="采集源" v={status.last.source ?? '—'} />
                <Row k="页数" v={String(status.last.pages ?? 0)} />
                <Row k="入库条数" v={String(status.last.imported ?? 0)} />
                <Row k="尝试次数" v={String(status.last.attempts ?? 0)} />
                <Row k="时间" v={status.last.at ?? '—'} />
                {status.last.error ? (
                  <div className="sm:col-span-2">
                    <dt className="text-xs text-fg3">错误</dt>
                    <dd className="mt-1 rounded-chip bg-tomato px-2 py-1 text-xs text-ink">
                      {status.last.error}
                    </dd>
                  </div>
                ) : null}
              </dl>
            ) : (
              <p className="empty">还没有跑过任务</p>
            )}
          </div>

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">采集历史</h3>
            <div className="overflow-x-auto rounded-control bg-tile2">
              <table className="tbl">
                <thead>
                  <tr>
                    <th>来源</th>
                    <th className="num">入库</th>
                    <th className="num">尝试</th>
                    <th>状态</th>
                    <th>时间</th>
                  </tr>
                </thead>
                <tbody>
                  {jobs.length === 0 ? (
                    <tr>
                      <td colSpan={5}>
                        <div className="empty">还没有任务</div>
                      </td>
                    </tr>
                  ) : (
                    jobs.map((j) => (
                      <tr key={j.id}>
                        <td>{j.source_url}</td>
                        <td className="num">{j.imported}</td>
                        <td className="num">{j.attempts}</td>
                        <td>{j.status}</td>
                        <td>{j.started_at}</td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </section>

      <SplitHandle target="side" />

      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">新建采集</h3>
        </div>
        <div className="pane-body">
          <div className="flex flex-col gap-3 p-4">
            <label className="flex flex-col gap-1.5" htmlFor="collect-source">
              <span className="text-xs text-fg3">选择采集源</span>
              <Select
                value={sourceID}
                placeholder="手动填写地址"
                options={[
                  { value: '', label: '手动填写地址' },
                  ...sources.map((s) => ({ value: String(s.id), label: `${s.name}（${s.api_url}）` })),
                ]}
                onChange={setSourceID}
                ariaLabel="采集源" id="collect-source"
              />
            </label>
            <label className="flex flex-col gap-1.5" htmlFor="collect-source-url">
              <span className="text-xs text-fg3">采集源地址</span>
              <input
                className="ctl" id="collect-source-url"
                placeholder="https://example.com"
                value={source}
                onChange={(e) => setSource(e.target.value)}
              />
              <span className="text-xs text-fg3">填写 macCMS 兼容站点根地址，不带 /api.php</span>
            </label>
            <label className="flex flex-col gap-1.5" htmlFor="collect-pages">
              <span className="text-xs text-fg3">抓取页数</span>
              <input
                className="ctl" id="collect-pages"
                inputMode="numeric"
                value={pages}
                onChange={(e) => setPages(e.target.value)}
              />
            </label>

            {error ? <p className="rounded-chip bg-tomato px-2 py-1 text-xs text-ink">{error}</p> : null}
            {notice ? <p className="text-xs text-success">{notice}</p> : null}
          </div>
        </div>
        <div className="pane-foot">
          <span className="flex-1" />
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy || !status.enabled || source.trim() === ''}
            onClick={() => void enqueue()}
          >
            {busy ? '提交中…' : '开始采集'}
          </button>
        </div>
      </section>
      </div>

      {/* 上下分隔：拖动调整「分类绑定」的高度，双击恢复默认 */}
      <SplitHandle target="bind" orientation="row" />
      <div
        /* grid 单格：卡片会被拉伸成整块，拖高度时卡片本身跟着变高，不会出现"卡片动了但高度不变" */
        className="grid w-full min-h-0"
        style={{ flex: '0 0 var(--sf-bind-h, auto)' }}
      >
        <BindPanel />
      </div>
    </div>
  );
}

function Stat({ label, value, warn }: { label: string; value: number; warn?: boolean }) {
  return (
    <div className="rounded-control bg-tile2 px-3 py-2">
      <div className="text-xs text-fg3">{label}</div>
      <div className={`mt-1 text-xl font-semibold ${warn ? 'text-tomato' : 'text-fg'}`}>{value}</div>
    </div>
  );
}

function Row({ k, v }: { k: string; v: string }) {
  return (
    <div className="flex min-w-0 gap-2">
      <dt className="w-20 shrink-0 text-xs text-fg3">{k}</dt>
      <dd className="min-w-0 truncate text-fg2">{v}</dd>
    </div>
  );
}

