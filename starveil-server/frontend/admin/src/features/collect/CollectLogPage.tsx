import { useCallback, useEffect, useState } from 'react';
import { QueuePanel } from './QueuePanel';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { useToast } from '@/components/ui/Toast';

/**
 * 采集日志页：运行监控 + 实时日志 / 队列 + 持久化断点续采 + 采集历史。
 */

type LastJob = {
  id?: string;
  job_id?: number;
  source_id?: number;
  source?: string;
  pages?: number;
  pages_done?: number;
  next_page?: number;
  imported?: number;
  updated?: number;
  skipped?: number;
  attempts?: number;
  at?: string;
  status?: string;
  error?: string;
};

export type CheckpointRow = {
  source_id: number;
  source_name: string;
  source_url: string;
  job_id: number;
  pages: number;
  pages_done: number;
  next_page: number;
  page_from: number;
  page_limit: number;
  imported: number;
  updated: number;
  skipped: number;
  recent_hours: number;
  keyword: string;
  status: string;
  error: string;
  updated_at: string;
};

type Current = { id: string; source_id: number; pages: number; started_at: string };

type Status = {
  enabled: boolean;
  paused?: boolean;
  queued?: number;
  dead?: number;
  current?: Current | null;
  last?: LastJob;
  checkpoints?: CheckpointRow[];
};

type JobRow = {
  id: number;
  source_url: string;
  pages: number;
  pages_done: number;
  next_page: number;
  imported: number;
  updated: number;
  skipped: number;
  attempts: number;
  status: string;
  error: string;
  started_at: string;
};

type JobsPayload = { list: JobRow[]; page: number; limit: number; total: number; pages: number };

const PAGE_SIZE = 10;

export function CollectLogPage() {
  const [authed, setAuthed] = useState(true);
  const [status, setStatus] = useState<Status>({ enabled: false });
  const [jobs, setJobs] = useState<JobRow[]>([]);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [resumingID, setResumingID] = useState<number | null>(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const toast = useToast();
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);

  const load = useCallback(async (wantPage: number, silent = false) => {
    try {
      const opts = silent ? { silent: true } : undefined;
      const [st, rows] = await Promise.all([
        api.get<Status>('collect/status', undefined, opts),
        api.get<JobsPayload>(`collect/jobs?page=${wantPage}&limit=${PAGE_SIZE}`, undefined, opts),
      ]);
      setStatus(st);
      setJobs(rows.list ?? []);
      setPages(rows.pages ?? 1);
      setTotal(rows.total ?? 0);
      setError('');
    } catch (err) {
      const msg = errorText(err, '读取采集状态失败');
      setError(msg);
      setAuthed(msg !== '登录已过期，请重新登录');
    }
  }, []);

  useEffect(() => {
    void load(page);
    // 顶部「排队中 / 死信 / 最近入库（剧）」、断点续采槽位与采集历史随采集进度 3 秒静默刷新
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') void load(page, true);
    }, 3000);
    return () => window.clearInterval(timer);
  }, [load, page]);

  async function resumeJob(jobID: number) {
    setResumingID(jobID);
    setError('');
    setNotice('');
    try {
      const res = await api.post<{ job_id: number; next_page: number }>('collect/resume', { job_id: jobID });
      setNotice(`已从第 ${res.next_page} 页恢复入队`);
      await load(page, true);
    } catch (err) {
      setError(errorText(err, '断点续采失败'));
    } finally {
      setResumingID(null);
    }
  }

  useAuthGuard(authed);

  const checkpoints = status.checkpoints ?? [];
  const checkpointByJob = new Map<number, CheckpointRow>(checkpoints.map((c) => [c.job_id, c]));

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
      <section className="pane min-h-0">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">采集队列</h2>
          <StatusBadge status={status} />
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={() => void load(page)}>
            刷新
          </button>
        </div>

        <div className="pane-body">
          <div className="grid grid-cols-1 gap-3 p-4 sm:grid-cols-3">
            <Stat label="排队中（待采）" value={status.queued ?? 0} />
            <Stat label="死信" value={status.dead ?? 0} warn={(status.dead ?? 0) > 0} />
            <Stat label="最近新增（剧）" value={status.last?.imported ?? 0} />
          </div>

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">实时日志与队列</h3>
            <QueuePanel onChange={() => void load(page, true)} />
          </div>

          {checkpoints.length > 0 ? (
            <div className="px-4 pb-4">
              <div className="mb-2 flex items-center gap-2">
                <h3 className="text-xs text-fg3">待续采断点</h3>
                <span className="text-mini text-fg3">每源只保留最新一条，完成或手动重采即清除</span>
              </div>
              <div className="flex flex-col gap-2">
                {checkpoints.map((cp) => (
                  <div
                    key={cp.source_id}
                    className="flex flex-wrap items-center gap-3 rounded-control border border-line/40 bg-tile2 px-3 py-2"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="badge badge-warn">
                          {cp.status === 'canceled' ? '已停止' : '已中断'}
                        </span>
                        <span className="text-xs font-semibold text-fg">{cp.source_name || `源 #${cp.source_id}`}</span>
                        <span className="font-mono text-mini text-fg2">
                          断点第 {cp.next_page} 页 · 已采 {cp.pages_done}{cp.pages > 0 ? `/${cp.pages}` : ''} 页 · 新增 {cp.imported} 部 · 更新 {cp.updated ?? 0} 部
                        </span>
                      </div>
                      <p className="mt-1 truncate font-mono text-mini text-fg3" title={cp.error || cp.source_url}>
                        {cp.error || cp.source_url}
                      </p>
                    </div>
                    <button
                      type="button"
                      className="btn btn-sm btn-primary"
                      disabled={resumingID === cp.job_id || !status.enabled}
                      onClick={() => void resumeJob(cp.job_id)}
                    >
                      {resumingID === cp.job_id ? '入队中…' : `从第 ${cp.next_page} 页续采`}
                    </button>
                  </div>
                ))}
              </div>
            </div>
          ) : null}

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">最近一次任务</h3>
            {status.last ? (
              <LastJobCard
                job={status.last}
                checkpoint={status.last.job_id ? checkpointByJob.get(status.last.job_id) : undefined}
                resumingID={resumingID}
                enabled={status.enabled}
                onResume={(id) => void resumeJob(id)}
              />
            ) : (
              <p className="rounded-control bg-tile2 px-3 py-6 text-center text-xs text-fg3">
                还没有跑过任务
              </p>
            )}
          </div>

          <div className="px-4 pb-4">
            <div className="mb-2 flex items-center gap-2">
              <h3 className="text-xs text-fg3">采集历史</h3>
              <span className="text-mini text-fg3">共 {total} 条</span>
            </div>
            <JobsTable
              jobs={jobs}
              checkpointByJob={checkpointByJob}
              resumingID={resumingID}
              enabled={status.enabled}
              onResume={(id) => void resumeJob(id)}
            />
            <Pager page={page} pages={pages} total={total} onPage={setPage} />
          </div>
        </div>
      </section>
    </div>
  );
}

function StatusBadge({ status }: { status: Status }) {
  if (!status.enabled) return <span className="badge badge-warn">Redis 未就绪</span>;
  if (status.paused) return <span className="badge badge-warn">已暂停</span>;
  if (status.current) {
    return (
      <span className="badge badge-ok">
        {status.current.pages > 0 ? `采集中 · ${status.current.pages} 页` : '采集中 · 进行中'}
      </span>
    );
  }
  return <span className="badge badge-ok">就绪</span>;
}

function LastJobCard({
  job,
  checkpoint,
  resumingID,
  enabled,
  onResume,
}: {
  job: LastJob;
  checkpoint?: CheckpointRow;
  resumingID: number | null;
  enabled: boolean;
  onResume: (jobID: number) => void;
}) {
  return (
    <div className="rounded-control border border-line/40 bg-tile2">
      <div className="flex flex-wrap items-center gap-x-6 gap-y-1 border-b border-line/40 px-3 py-2">
        <Field k="任务 id" v={job.id ?? '—'} mono />
        <Field k="页数" v={job.pages ? String(job.pages) : '全部'} />
        <Field k="新增" v={`${job.imported ?? 0} 部`} />
        <Field k="更新" v={`${job.updated ?? 0} 部`} />
        <Field k="跳过" v={`${job.skipped ?? 0} 部`} tone={(job.skipped ?? 0) > 0 ? 'warn' : undefined} />
        <Field k="尝试" v={String(job.attempts ?? 0)} />
        <Field k="时间" v={job.at ?? '—'} />
        {checkpoint ? (
          <div className="ml-auto">
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={resumingID === checkpoint.job_id || !enabled}
              onClick={() => onResume(checkpoint.job_id)}
            >
              {resumingID === checkpoint.job_id ? '入队中…' : `从第 ${checkpoint.next_page} 页断点续采`}
            </button>
          </div>
        ) : null}
      </div>
      <div className="px-3 py-2">
        <div className="truncate font-mono text-mini text-fg3" title={job.source}>
          {job.source ?? '—'}
        </div>
        {job.error ? (
          <p className="mt-1.5 rounded-chip bg-tomato px-2 py-1 text-xs break-all text-ink">
            {job.error}
          </p>
        ) : null}
      </div>
    </div>
  );
}

function Field({ k, v, mono, tone }: { k: string; v: string; mono?: boolean; tone?: 'warn' }) {
  return (
    <span className="flex items-baseline gap-1.5">
      <span className="text-mini text-fg3">{k}</span>
      <span className={`text-xs ${mono ? 'font-mono' : ''} ${tone === 'warn' ? 'text-warn' : 'text-fg2'}`}>
        {v}
      </span>
    </span>
  );
}

function JobsTable({
  jobs,
  checkpointByJob,
  resumingID,
  enabled,
  onResume,
}: {
  jobs: JobRow[];
  checkpointByJob: Map<number, CheckpointRow>;
  resumingID: number | null;
  enabled: boolean;
  onResume: (jobID: number) => void;
}) {
  return (
    <div className="overflow-x-auto rounded-control bg-tile2">
      <table className="tbl">
        <thead>
          <tr>
            <th>来源</th>
            <th className="num">新增(部)</th>
            <th className="num">更新(部)</th>
            <th className="num">跳过(部)</th>
            <th className="num">进度</th>
            <th className="num">尝试</th>
            <th>状态</th>
            <th>时间</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          {jobs.length === 0 ? (
            <tr>
              <td colSpan={9}>
                <div className="empty">还没有任务</div>
              </td>
            </tr>
          ) : (
            jobs.map((j) => {
              const cp = checkpointByJob.get(j.id);
              return (
                <tr key={j.id}>
                  <td className="max-w-0 truncate" title={j.error ? `${j.source_url} — ${j.error}` : j.source_url}>
                    <span className="block truncate">{j.source_url}</span>
                    {j.error ? <span className="block truncate text-mini text-tomato">{j.error}</span> : null}
                  </td>
                  <td className="num">{j.imported}</td>
                  <td className="num">{j.updated ?? 0}</td>
                  <td className="num" title="因分类未绑定或脏数据被跳过">
                    {j.skipped > 0 ? <span className="text-warn">{j.skipped}</span> : j.skipped}
                  </td>
                  <td className="num font-mono text-mini">
                    {j.pages > 0 ? `${j.pages_done}/${j.pages}` : `${j.pages_done} 页`}
                  </td>
                  <td className="num">{j.attempts}</td>
                  <td>{j.status}</td>
                  <td>{j.started_at}</td>
                  <td>
                    {cp ? (
                      <button
                        type="button"
                        className="btn btn-sm btn-primary"
                        disabled={resumingID === j.id || !enabled}
                        onClick={() => onResume(j.id)}
                      >
                        {resumingID === j.id ? '入队中…' : `续采第 ${cp.next_page} 页`}
                      </button>
                    ) : j.status === 'queued' ? (
                      <span className="text-mini text-fg3">排队中</span>
                    ) : (
                      <span className="text-mini text-fg3">—</span>
                    )}
                  </td>
                </tr>
              );
            })
          )}
        </tbody>
      </table>
    </div>
  );
}

function Pager(
  { page, pages, total, onPage }: { page: number; pages: number; total: number; onPage: (p: number) => void },
) {
  if (total === 0) return null;
  return (
    <div className="mt-2 flex items-center gap-2">
      <span className="text-mini text-fg3">第 {page} / {Math.max(pages, 1)} 页</span>
      <span className="flex-1" />
      <button
        type="button" className="btn btn-ghost"
        disabled={page <= 1} onClick={() => onPage(page - 1)}
      >
        上一页
      </button>
      <button
        type="button" className="btn btn-ghost"
        disabled={page >= pages} onClick={() => onPage(page + 1)}
      >
        下一页
      </button>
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
