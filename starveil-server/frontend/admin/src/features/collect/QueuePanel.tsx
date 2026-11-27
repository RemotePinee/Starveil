import { useCallback, useEffect, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { useToast } from '@/components/ui/Toast';
import { LogJobTabs, type ActiveJob } from './LogJobTabs';

/**
 * 采集运行监控与队列运维。
 *
 * 把「实时日志 / 待采排队 / 死信」收到同一个日志窗口里通过标签切换，
 * 避免页面上堆两个长得一模一样的黑框终端；当前运行任务放在上方条状卡片，
 * 数据全部来自 collect_job / collect_log，2 秒静默轮询刷新。
 */

type Job = {
  id: string;
  source_id: number;
  source_url: string;
  pages: number;
  recent_hours: number;
  keyword: string;
  ids: number[] | null;
  attempts: number;
  enqueued_at: string;
  raw?: string;
  decode_error?: string;
};

type Payload = { pending: Job[]; dead: Job[]; paused: boolean };

type CurrentJob = {
  id: number;
  source_url: string;
  pages: number;
  pages_done: number;
  imported: number;
  updated: number;
  skipped: number;
  status: string;
  error: string;
  started_at: string;
  heartbeat_at: string;
};

type CurrentPayload = {
  enabled: boolean;
  queued: number;
  dead: number;
  paused: boolean;
  job: CurrentJob | null;
};

type JobLog = { id: number; at: string; level: string; msg: string };

type ActivePayload = { enabled: boolean; count: number; jobs: ActiveJob[] };

/** 一条任务的人话描述：哪来的、采什么、什么时候排的。 */
function describe(j: Job): string {
  if (j.raw) return `无法解析的任务：${j.raw.slice(0, 120)}`;
  if (j.ids && j.ids.length > 0) return `指定 ${j.ids.length} 部 · 源 #${j.source_id}`;
  if (j.keyword) return `关键词「${j.keyword}」· ${j.pages > 0 ? `${j.pages} 页` : '全部'}`;
  if (j.recent_hours > 0) {
    const label = j.recent_hours === 24 ? '当天' : j.recent_hours === 168 ? '本周' : `最近 ${j.recent_hours} 小时`;
    return `采${label} · ${j.pages > 0 ? `${j.pages} 页` : '全部'}`;
  }
  return j.pages > 0 ? `全量 ${j.pages} 页` : '全量全部页';
}

export function QueuePanel({ onChange }: { onChange?: () => void }) {
  const queryClient = useQueryClient();
  const confirm = useConfirm();
  const toast = useToast();
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [tab, setTab] = useState<'logs' | 'pending' | 'dead'>('logs');
  const [autoScroll, setAutoScroll] = useState(true);
  const scroller = useRef<HTMLDivElement | null>(null);
  const [cur, setCur] = useState<CurrentPayload | null>(null);
  const [logs, setLogs] = useState<JobLog[]>([]);
  const [logJobID, setLogJobID] = useState(0);
  // 并发时会有多条任务同时在跑：日志按任务切开，标签在日志框上方
  const [activeJobs, setActiveJobs] = useState<ActiveJob[]>([]);
  // 只有"用户点标签切换"才播翻转入场。用轮询里的 id 变化当 key，会在空闲时
  // 0↔最后一条来回跳，日志框每 2 秒重播一次动画——看起来就是一直在闪。
  const [flip, setFlip] = useState(0);
  const prevJobID = useRef<number | null | undefined>(undefined);
  const tabRef = useRef(tab);
  tabRef.current = tab;
  const logJobIDRef = useRef(logJobID);
  logJobIDRef.current = logJobID;
  const logsFetchedRef = useRef(false);

  const queueQuery = useQuery({
    queryKey: ['collect', 'queue'],
    queryFn: () => api.get<Payload>('collect/queue'),
    staleTime: 3000,
  });
  const data = queueQuery.data ?? null;

  useEffect(() => {
    if (queueQuery.error) setError(errorText(queueQuery.error, '读取队列失败'));
  }, [queueQuery.error]);

  const load = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: ['collect', 'queue'] });
  }, [queryClient]);

  // 静默轮询当前任务与实时日志：运行中 2s、空闲 6s、页面隐藏即暂停；current 与 active 并发请求。
  useEffect(() => {
    let alive = true;
    let timer: number | undefined;
    const tick = async () => {
      let nextDelay = 6000;
      try {
        if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return;
        const silent = { silent: true };
        const [payload, act] = await Promise.all([
          api.get<CurrentPayload>('collect/current', undefined, silent),
          api.get<ActivePayload>('collect/active', undefined, silent),
        ]);
        if (!alive) return;
        setCur(payload);
        queryClient.setQueryData(['shell', 'collect-current'], payload);

        const activeID = payload.job?.id ?? null;
        if (prevJobID.current !== undefined && prevJobID.current !== activeID) {
          void load();
          onChange?.();
        }
        prevJobID.current = activeID;

        const jobs = act.jobs ?? [];
        setActiveJobs(jobs);
        const curJobID = logJobIDRef.current;
        const selected = jobs.some((j) => j.id === curJobID) ? curJobID : (jobs[0]?.id ?? curJobID);

        const isActive = Boolean(payload.job || payload.queued > 0 || jobs.length > 0);
        if (isActive) nextDelay = 2000;

        if (tabRef.current === 'logs' || isActive || !logsFetchedRef.current) {
          const wantID = selected;
          const query = wantID > 0 ? `collect/logs?job_id=${wantID}&limit=200` : 'collect/logs?limit=200';
          const res = await api.get<{ job_id: number; list: JobLog[] }>(query, undefined, silent);
          if (alive) {
            logsFetchedRef.current = true;
            setLogs(res.list ?? []);
            setLogJobID((prev) => (prev > 0 ? prev : (res.job_id ?? wantID)));
          }
        }
      } catch {
        // 轮询失败不弹提示：下一次 tick 会恢复，避免弹窗刷屏
      } finally {
        if (alive) timer = window.setTimeout(() => void tick(), nextDelay);
      }
    };
    const onVis = () => {
      if (document.visibilityState === 'visible') {
        if (timer !== undefined) window.clearTimeout(timer);
        void tick();
      }
    };
    void tick();
    document.addEventListener('visibilitychange', onVis);
    return () => {
      alive = false;
      if (timer !== undefined) window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', onVis);
    };
  }, [load, onChange, queryClient]);

  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);

  useEffect(() => {
    if (!autoScroll) return;
    const el = scroller.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
  }, [logs, data, tab, autoScroll]);

  async function stopCurrent() {
    const job = cur?.job;
    if (!job) return;
    const ok = await confirm({
      title: '停止当前采集任务？',
      body: `任务 #${job.id} 已新增 ${job.imported} 部、更新 ${job.updated ?? 0} 部，最多等当前这一页处理完就停。断点页码会保留，稍后可继续断点续采。`,
      okText: '停止',
      danger: true,
    });
    if (!ok) return;
    setBusy(true);
    setError('');
    try {
      await api.post('collect/queue/cancel', { job_id: job.id });
      setNotice('已请求停止，等待当前这一页收尾');
    } catch (err) {
      setError(errorText(err, '停止失败'));
    } finally {
      setBusy(false);
    }
  }

  async function togglePause() {
    if (!data) return;
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ paused: boolean }>(
        'collect/queue/pause', { paused: !data.paused },
      );
      setNotice(res.paused ? '已暂停消费，队列保持不变' : '已恢复消费');
      await load();
      onChange?.();
    } catch (err) {
      setError(errorText(err, '操作失败'));
    } finally {
      setBusy(false);
    }
  }

  async function clear() {
    if (tab === 'logs') return;
    const what = tab === 'dead' ? '死信' : '待采任务';
    const ok = await confirm({
      title: `清空${what}？`,
      body: tab === 'dead'
        ? '死信是重试满次数后放弃的任务，清掉后无法再排查它们的失败原因。'
        : '排队的任务会被直接丢弃，正在执行的那一条不受影响。',
      okText: '清空',
      danger: true,
    });
    if (!ok) return;
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ cleared: number }>('collect/queue/clear', { dead: tab === 'dead' });
      setNotice(`已清空 ${res.cleared} 条${what}`);
      await load();
      onChange?.();
    } catch (err) {
      setError(errorText(err, '清空失败'));
    } finally {
      setBusy(false);
    }
  }

  const queueRows = tab === 'dead' ? data?.dead ?? [] : data?.pending ?? [];
  const boxLabel = tab === 'logs'
    ? `collect_log${logJobID > 0 ? ` · 任务 #${logJobID}` : ''}`
    : tab === 'dead' ? 'collect:dead' : 'collect:queue';
  const itemCount = tab === 'logs' ? logs.length : queueRows.length;

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className={tab === 'logs' ? 'btn btn-primary' : 'btn btn-ghost'}
          onClick={() => setTab('logs')}
        >
          实时日志 {logs.length}
        </button>
        <button
          type="button"
          className={tab === 'pending' ? 'btn btn-primary' : 'btn btn-ghost'}
          onClick={() => setTab('pending')}
        >
          待采排队 {cur?.queued ?? data?.pending.length ?? 0}
        </button>
        <button
          type="button"
          className={tab === 'dead' ? 'btn btn-primary' : 'btn btn-ghost'}
          onClick={() => setTab('dead')}
        >
          死信 {cur?.dead ?? data?.dead.length ?? 0}
        </button>

        <span className="flex-1" />

        <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => void load()}>
          刷新队列
        </button>
        <button type="button" className="btn btn-ghost" disabled={busy || !data} onClick={() => void togglePause()}>
          {data?.paused ? '恢复消费' : '暂停消费'}
        </button>
        {tab !== 'logs' ? (
          <button
            type="button" className="btn btn-danger"
            disabled={busy || queueRows.length === 0} onClick={() => void clear()}
          >
            清空{tab === 'dead' ? '死信' : '待采'}
          </button>
        ) : null}
      </div>

      {data?.paused ? (
        <p className="rounded-chip bg-tile2 px-2 py-1 text-xs text-warn">
          消费已暂停：worker 不再取新任务，队列里的任务原样保留。
        </p>
      ) : null}

      {/* 当前运行中任务：按剧（部）计数，数据直接来自 collect_job */}
      {cur?.job ? (
        <div className="rounded-control bg-tile2 px-3 py-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="badge badge-ok">采集中</span>
            <span className="font-mono text-mini text-fg3">任务 #{cur.job.id}</span>
            <span className="text-mini text-fg2">
              新增 {cur.job.imported} 部 · 更新 {cur.job.updated ?? 0} 部 · 跳过 {cur.job.skipped} 部 ·
              {' '}第 {cur.job.pages_done} 页{cur.job.pages > 0 ? ` / ${cur.job.pages} 页` : ''}
            </span>
            <span className="flex-1" />
            <button
              type="button" className="btn btn-sm btn-danger"
              disabled={busy} onClick={() => void stopCurrent()}
            >
              停止当前任务
            </button>
          </div>
          {cur.job.pages > 0 ? (
            <div className="mt-2 h-1 w-full overflow-hidden rounded-pill bg-canvas">
              <div
                className="h-full bg-lime"
                style={{ width: `${Math.min(100, (cur.job.pages_done / cur.job.pages) * 100)}%` }}
              />
            </div>
          ) : null}
          <p className="mt-1 font-mono text-micro text-fg3">
            最后心跳 {cur.job.heartbeat_at || '—'} · 开始 {cur.job.started_at || '—'}
          </p>
        </div>
      ) : null}

      {/* 并发采集的任务标签：一条任务一个药丸，超过 8 条收进「+N」，点选换到第 8 位 */}
      {tab === 'logs' && activeJobs.length > 0 ? (
        <LogJobTabs
          jobs={activeJobs}
          selected={logJobID}
          onSelect={(id) => {
            setLogJobID(id);
            setFlip((n) => n + 1); // 用户主动切，才播一次翻转入场
          }}
        />
      ) : null}

      {/*
        唯一黑底终端框：实时日志 / 待采排队 / 死信共用同一视图，不上下叠两个框。
        key 跟着「看哪一条日志」变：切任务时整框重新挂载，播放一次翻转入场（.sf-page-flip）。
      */}
      <div
        key={tab === 'logs' ? `log-${flip}` : tab}
        className="sf-page-flip rounded-control border border-line/40 bg-canvas"
      >
        <div className="flex items-center gap-2 border-b border-line/40 px-3 py-1.5">
          <span className="h-1.5 w-1.5 rounded-full bg-tomato" />
          <span className="h-1.5 w-1.5 rounded-full bg-warn" />
          <span className="h-1.5 w-1.5 rounded-full bg-success" />
          <span className="ml-1 font-mono text-mini text-fg3">{boxLabel}</span>
          <span className="ml-auto font-mono text-mini text-fg3">{itemCount} 条</span>
          <button
            type="button"
            className="font-mono text-mini text-fg3 hover:text-fg"
            onClick={() => setAutoScroll((v) => !v)}
          >
            {autoScroll ? '‖ 暂停滚动' : '▶ 恢复滚动'}
          </button>
        </div>

        <div ref={scroller} className="h-60 overflow-auto">
          {tab === 'logs' ? (
            logs.length === 0 ? (
              <p className="px-3 py-6 text-center font-mono text-mini text-fg3">
                # 暂无实时日志，发起采集后会每页滚动输出入库明细
              </p>
            ) : (
              <ol className="py-1">
                {logs.map((l) => (
                  <li key={l.id} className="flex gap-2 px-3 py-0.5 font-mono text-mini leading-relaxed">
                    <span className="w-16 shrink-0 text-fg3/70">{l.at}</span>
                    <span
                      className={
                        l.level === 'error' ? 'text-tomato'
                          : l.level === 'warn' ? 'text-warn' : 'text-fg2'
                      }
                    >
                      {l.msg}
                    </span>
                  </li>
                ))}
              </ol>
            )
          ) : queueRows.length === 0 ? (
            <p className="px-3 py-6 text-center font-mono text-mini text-fg3">
              {tab === 'dead'
                ? '# 没有死信'
                : '# 等待队列是空的（正在执行的任务已出队并在上方显示进度）'}
            </p>
          ) : (
            <ol className="py-1">
              {queueRows.map((j, i) => (
                <li
                  key={`${j.id}-${i}`}
                  className="flex gap-2 px-3 py-1 font-mono text-mini leading-relaxed hover:bg-tile2/40"
                >
                  <span className="w-6 shrink-0 select-none text-right text-fg3/60">{i + 1}</span>
                  <span className="w-32 shrink-0 text-fg3">{j.enqueued_at || '—'}</span>
                  <span className="min-w-0 flex-1">
                    <span className={tab === 'dead' ? 'text-tomato' : 'text-fg2'}>{describe(j)}</span>
                    {j.attempts > 0 ? <span className="text-warn">{` retry=${j.attempts}`}</span> : null}
                  </span>
                  <span className="max-w-md shrink-0 truncate text-fg3" title={j.source_url}>
                    {j.source_url}
                  </span>
                </li>
              ))}
            </ol>
          )}
        </div>
      </div>
    </div>
  );
}
