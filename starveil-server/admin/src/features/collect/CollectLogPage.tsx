import { useCallback, useEffect, useState } from 'react';
import { QueuePanel } from './QueuePanel';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

/**
 * 采集日志页。
 *
 * 队列明细、采集历史、最近一次任务都放这里——采集页是用来新建采集的，
 * 那三块堆在它右边只会把操作区挤扁，而且日志本来就该能单独开着看。
 */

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

type Current = { id: string; source_id: number; pages: number; started_at: string };

type Status = {
  enabled: boolean;
  paused?: boolean;
  queued?: number;
  dead?: number;
  current?: Current | null;
  last?: LastJob;
};

type JobRow = {
  id: number;
  source_url: string;
  pages: number;
  imported: number;
  skipped: number;
  attempts: number;
  status: string;
  error: string;
  started_at: string;
};

export function CollectLogPage() {
  const [authed, setAuthed] = useState(true);
  const [status, setStatus] = useState<Status>({ enabled: false });
  const [jobs, setJobs] = useState<JobRow[]>([]);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      const [st, rows] = await Promise.all([
        api.get<Status>('collect/status'),
        api.get<{ list: JobRow[] }>('collect/jobs'),
      ]);
      setStatus(st);
      setJobs(rows.list ?? []);
      setError('');
    } catch (err) {
      const msg = errorText(err, '读取采集状态失败');
      setError(msg);
      setAuthed(msg !== '登录已过期，请重新登录');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useAuthGuard(authed);

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">采集队列</h2>
          <StatusBadge status={status} />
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

          {error ? (
            <p className="mx-4 mb-4 rounded-chip bg-tomato px-2 py-1 text-xs break-all text-ink">
              {error}
            </p>
          ) : null}

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">队列日志</h3>
            <QueuePanel onChange={() => void load()} />
          </div>

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">最近一次任务</h3>
            {status.last ? <LastJobDetail job={status.last} /> : (
              <p className="empty">还没有跑过任务</p>
            )}
          </div>

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">采集历史</h3>
            <JobsTable jobs={jobs} />
          </div>
        </div>
      </section>
    </div>
  );
}

/**
 * 状态标签：就绪 / 采集中 / 已暂停 / 未就绪。
 *
 * 之前是「运行中」写死的——Redis 配了就一直绿着，既看不出 worker 在不在跑，
 * 也看不出有没有任务正在采。
 */
function StatusBadge({ status }: { status: Status }) {
  if (!status.enabled) {
    return <span className="badge badge-warn">Redis 未就绪</span>;
  }
  if (status.paused) {
    return <span className="badge badge-warn">已暂停</span>;
  }
  if (status.current) {
    return <span className="badge badge-ok">采集中 · 第 {status.current.pages} 页</span>;
  }
  return <span className="badge badge-ok">就绪</span>;
}

function LastJobDetail({ job }: { job: LastJob }) {
  return (
    <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-2">
      <Row k="任务 id" v={job.id ?? '—'} />
      <Row k="采集源" v={job.source ?? '—'} />
      <Row k="页数" v={String(job.pages ?? 0)} />
      <Row k="入库条数" v={String(job.imported ?? 0)} />
      <Row k="跳过（未绑分类）" v={String(job.skipped ?? 0)} />
      <Row k="尝试次数" v={String(job.attempts ?? 0)} />
      <Row k="时间" v={job.at ?? '—'} />
      {job.error ? (
        <div className="sm:col-span-2">
          <dt className="text-xs text-fg3">错误</dt>
          {/* break-all：JSON/XML 的报错很长，不折行会被容器截断，只看到前半句 */}
          <dd className="mt-1 rounded-chip bg-tomato px-2 py-1 text-xs break-all text-ink">
            {job.error}
          </dd>
        </div>
      ) : null}
    </dl>
  );
}

function JobsTable({ jobs }: { jobs: JobRow[] }) {
  return (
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
                  {j.skipped > 0 ? <span className="text-warn">{j.skipped}</span> : j.skipped}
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
  );
}

function Stat({ label, value, warn }: { label: string; value: number; warn?: boolean }) {
  return (
    <div className="rounded-control bg-tile2 px-4 py-3">
      <div className="text-xs text-fg3">{label}</div>
      <div className={`mt-1 font-mono text-xl ${warn ? 'text-tomato' : 'text-fg'}`}>{value}</div>
    </div>
  );
}

function Row({ k, v }: { k: string; v: string }) {
  return (
    <div className="flex gap-2">
      <dt className="shrink-0 text-xs text-fg3">{k}</dt>
      <dd className="min-w-0 truncate text-xs text-fg2">{v}</dd>
    </div>
  );
}
