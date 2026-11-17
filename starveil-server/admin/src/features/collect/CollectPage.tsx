import { useCallback, useEffect, useState } from 'react';
import { Select } from '@/components/ui/Select';
import { CollectPreviewModal, type CollectScope } from './CollectPreviewModal';
import { QueuePanel } from './QueuePanel';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { BindPanel } from './BindPanel';

type LastJob = {
  id?: string;
  source?: string;
  pages?: number;
  imported?: number;
  skipped?: number;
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
  /** 因分类未绑定被跳过的条数；与失败不同，绑完分类重采即可。 */
  skipped: number;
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
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  // 预览弹窗：选好源点「预览并采集」才打开，先把源站目录摊开
  const [previewing, setPreviewing] = useState(false);
  /* 首屏加载态：没有它的话列表初始 [] 会先渲染成空表，数据回来再突然填满 */
  const [, setLoading] = useState(true);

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

  /*
   * 入队一次采集。
   *
   * scope 决定 recent_hours（苹果CMS 的 h 参数）：
   *   day  → 24   只采当天更新的
   *   week → 168  只采本周更新的
   *   all  → 0    不限制，按页数全量
   * 之前的表单只能填页数，等于永远全量；增量是采集最常用的场景，必须有。
   */
  async function enqueue(pagesArg: number, scope: CollectScope, ids?: number[]) {
    const hours = scope === 'day' ? 24 : scope === 'week' ? 168 : 0;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('collect/enqueue', {
        source_id: sourceID ? Number(sourceID) : 0,
        source_url: source.trim(),
        pages: pagesArg,
        recent_hours: hours,
        // 非空表示「只采这几部」，后端走 ac=detail&ids=
        ids: ids ?? [],
      });
      setNotice(scope === 'all' ? '已入队，worker 会在后台处理' : '已入队（只采最近更新）');
      setPreviewing(false);
      await load();
    } catch (err) {
      setError(errorText(err, '入队失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  useAuthGuard(authed);

  return (
    <>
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
                <Row k="跳过（未绑分类）" v={String(status.last.skipped ?? 0)} />
                <Row k="尝试次数" v={String(status.last.attempts ?? 0)} />
                <Row k="时间" v={status.last.at ?? '—'} />
                {status.last.error ? (
                  <div className="sm:col-span-2">
                    <dt className="text-xs text-fg3">错误</dt>
                    {/* break-all：JSON/XML 的报错很长，不折行会被容器截断，只看到前半句 */}
                    <dd className="mt-1 rounded-chip bg-tomato px-2 py-1 text-xs break-all text-ink">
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
            <h3 className="mb-2 text-xs text-fg3">队列日志</h3>
            {/* 用 max-h 而不是 h：只有两条任务时不该撑出 256px 的空白 */}
            <div className="mb-3">
              <QueuePanel onChange={() => void load()} />
            </div>
          </div>

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">采集历史</h3>
            <div className="overflow-x-auto rounded-control bg-tile2">
              <table className="tbl">
                <thead>
                  <tr>
                    <th>来源</th>
                    <th className="num">入库</th>
                    <th className="num">跳过</th>
                    <th className="num">尝试</th>
                    <th>状态</th>
                    <th>时间</th>
                  </tr>
                </thead>
                <tbody>
                  {jobs.length === 0 ? (
                    <tr>
                      <td colSpan={6}>
                        <div className="empty">还没有任务</div>
                      </td>
                    </tr>
                  ) : (
                    jobs.map((j) => (
                      <tr key={j.id}>
                        <td>{j.source_url}</td>
                        <td className="num">{j.imported}</td>
                        {/* 跳过单独一列：只看「入库 33」会以为整批都进去了 */}
                        <td className="num" title="因分类未绑定被跳过">
                          {j.skipped > 0 ? (
                            <span className="text-warn">{j.skipped}</span>
                          ) : (
                            j.skipped
                          )}
                        </td>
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
            {/* 地址输入只在「手动填写地址」时出现：选了下拉已经有地址，再显示一遍是重复 */}
            {sourceID === '' ? (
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
            ) : null}
            <p className="text-xs text-fg3">
              {sourceID === ''
                ? '手填地址只能直接入队；要预览目录与绑定状态，请先在上面选中已保存的采集源。'
                : '点「预览并采集」可以浏览源站目录、按关键字搜索，再选采当天 / 采本周 / 采全部。'}
            </p>

            {error ? <p className="rounded-chip bg-tomato px-2 py-1 text-xs text-ink">{error}</p> : null}
            {notice ? <p className="text-xs text-success">{notice}</p> : null}
          </div>
        </div>
        <div className="pane-foot">
          <span className="flex-1" />
          <button
            type="button"
            className="btn btn-primary"
            /*
             * 预览必须选已保存的采集源：预览接口按 source_id 取地址与绑定关系，
             * 手填地址没有 id，拿不到「哪些分类已绑定」，预览会误导。
             * 之前这里只检查手填地址——选下拉时它是空的，按钮永远是灰的。
             */
            disabled={busy || !status.enabled || sourceID === ''}
            onClick={() => setPreviewing(true)}
          >
            预览并采集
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
        <BindPanel sourceID={sourceID} onSourceChange={setSourceID} />
      </div>
    </div>
      {previewing && sourceID ? (
        <CollectPreviewModal
          sourceID={Number(sourceID)}
          sourceName={sources.find((s) => String(s.id) === sourceID)?.name ?? '采集源'}
          onClose={() => setPreviewing(false)}
          onCollect={(p, scope, ids) => void enqueue(p, scope, ids)}
          busy={busy}
        />
      ) : null}
    </>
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

