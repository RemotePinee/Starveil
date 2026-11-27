export type LastJob = {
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

export type CollectStatus = {
  enabled: boolean;
  paused?: boolean;
  queued?: number;
  dead?: number;
  current?: { id: string; source_id: number; pages: number; started_at: string } | null;
  last?: LastJob;
  checkpoints?: CheckpointRow[];
};

export type JobRow = {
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

export function StatusBadge({ status }: { status: CollectStatus }) {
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

export function LastJobCard({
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

export function JobsTable({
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

export function Pager(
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

export function CollectStat({ label, value, warn }: { label: string; value: number; warn?: boolean }) {
  return (
    <div className="rounded-control bg-tile2 px-4 py-3">
      <div className="text-xs text-fg3">{label}</div>
      <div className={`mt-1 font-mono text-xl ${warn ? 'text-tomato' : 'text-fg'}`}>{value}</div>
    </div>
  );
}
