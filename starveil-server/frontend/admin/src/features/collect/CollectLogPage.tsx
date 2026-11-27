import { useEffect, useState } from 'react';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { QueuePanel } from './QueuePanel';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { useToast } from '@/components/ui/Toast';
import {
  CollectStat,
  JobsTable,
  LastJobCard,
  Pager,
  StatusBadge,
  type CheckpointRow,
  type CollectStatus,
  type JobRow,
} from './CollectJobHistory';

export type { CheckpointRow };

/**
 * 采集日志页：运行监控 + 实时日志 / 队列 + 持久化断点续采 + 采集历史。
 */

type JobsPayload = { list: JobRow[]; page: number; limit: number; total: number; pages: number };

const PAGE_SIZE = 10;
const DEFAULT_STATUS: CollectStatus = { enabled: false };
const EMPTY_JOBS: JobRow[] = [];

export function CollectLogPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const [page, setPage] = useState(1);
  const [resumingID, setResumingID] = useState<number | null>(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const toast = useToast();
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);

  const statusQuery = useQuery({
    queryKey: ['collect', 'status'],
    queryFn: () => api.get<CollectStatus>('collect/status', undefined, { silent: true }),
    refetchInterval: (q) => (q.state.data?.current || (q.state.data?.queued ?? 0) > 0 ? 3000 : 15_000),
    staleTime: 3000,
    meta: { silent: true },
  });

  const active = Boolean(statusQuery.data?.current || (statusQuery.data?.queued ?? 0) > 0);
  const jobsQuery = useQuery({
    queryKey: ['collect', 'jobs', page],
    queryFn: () => api.get<JobsPayload>(`collect/jobs?page=${page}&limit=${PAGE_SIZE}`, undefined, { silent: true }),
    placeholderData: keepPreviousData,
    refetchInterval: active ? 3000 : false,
    staleTime: 5000,
    meta: { silent: true },
  });

  useEffect(() => {
    const err = statusQuery.error ?? jobsQuery.error;
    if (!err) return;
    if (err instanceof AuthError) {
      setAuthed(false);
      return;
    }
    const msg = errorText(err, '读取采集状态失败');
    setError(msg);
    setAuthed(msg !== '登录已过期，请重新登录');
  }, [statusQuery.error, jobsQuery.error]);

  useEffect(() => {
    if (statusQuery.isSuccess || jobsQuery.isSuccess) setAuthed(true);
  }, [statusQuery.isSuccess, jobsQuery.isSuccess]);

  const refreshCollect = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['collect', 'status'] }),
    queryClient.invalidateQueries({ queryKey: ['collect', 'jobs'] }),
    queryClient.invalidateQueries({ queryKey: ['shell', 'collect-current'] }),
  ]);

  async function resumeJob(jobID: number) {
    setResumingID(jobID);
    setError('');
    setNotice('');
    try {
      const res = await api.post<{ job_id: number; next_page: number }>('collect/resume', { job_id: jobID });
      setNotice(`已从第 ${res.next_page} 页恢复入队`);
      void refreshCollect();
    } catch (err) {
      setError(errorText(err, '断点续采失败'));
    } finally {
      setResumingID(null);
    }
  }

  useAuthGuard(authed);

  const status = statusQuery.data ?? DEFAULT_STATUS;
  const jobs = jobsQuery.data?.list ?? EMPTY_JOBS;
  const pages = jobsQuery.data?.pages ?? 1;
  const total = jobsQuery.data?.total ?? 0;
  const checkpoints = status.checkpoints ?? [];
  const checkpointByJob = new Map<number, CheckpointRow>(checkpoints.map((c) => [c.job_id, c]));

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
      <section className="pane min-h-0">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">采集队列</h2>
          <StatusBadge status={status} />
          <span className="flex-1" />
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => {
              void refreshCollect();
              void queryClient.invalidateQueries({ queryKey: ['collect', 'queue'] });
            }}
          >
            刷新
          </button>
        </div>

        <div className="pane-body">
          <div className="grid grid-cols-1 gap-3 p-4 sm:grid-cols-3">
            <CollectStat label="排队中（待采）" value={status.queued ?? 0} />
            <CollectStat label="死信" value={status.dead ?? 0} warn={(status.dead ?? 0) > 0} />
            <CollectStat label="最近新增（剧）" value={status.last?.imported ?? 0} />
          </div>

          <div className="px-4 pb-4">
            <h3 className="mb-2 text-xs text-fg3">实时日志与队列</h3>
            <QueuePanel onChange={() => void refreshCollect()} />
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
