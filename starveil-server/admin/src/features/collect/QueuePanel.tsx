import { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';

/**
 * 队列日志与运维操作。
 *
 * 采集页原本只有「排队中 N / 死信 N」两个数字，运营看不到里面是什么任务、
 * 哪个源、什么时候排的，出问题只能翻 Redis。这里把它们摊开，并给出
 * 暂停 / 清空两个操作。
 *
 * 暂停与清空是两件事，别合并：
 *   暂停   worker 不再取新任务，队列原样保留，恢复后接着采；
 *   清空   DEL 掉整个键，不可逆。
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

/** 一条任务的人话描述：哪来的、采什么、什么时候排的。 */
function describe(j: Job): string {
  if (j.raw) return `无法解析的任务：${j.raw.slice(0, 120)}`;
  const when = j.enqueued_at || '—';
  if (j.ids && j.ids.length > 0) return `${when} · 指定 ${j.ids.length} 部（#${j.source_id}）`;
  if (j.keyword) return `${when} · 关键词「${j.keyword}」${j.pages} 页`;
  if (j.recent_hours > 0) {
    const label = j.recent_hours === 24 ? '当天' : j.recent_hours === 168 ? '本周' : `最近 ${j.recent_hours} 小时`;
    return `${when} · 采${label}${j.pages} 页`;
  }
  return `${when} · 全量 ${j.pages} 页`;
}

export function QueuePanel({ onChange }: { onChange?: () => void }) {
  const [data, setData] = useState<Payload | null>(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [tab, setTab] = useState<'pending' | 'dead'>('pending');

  const load = useCallback(async () => {
    try {
      setData(await api.get<Payload>('collect/queue'));
    } catch (err) {
      setError(errorText(err, '读取队列失败'));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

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
    const what = tab === 'dead' ? '死信' : '待采任务';
    // 清空不可逆，先确认一次
    if (!window.confirm(`确定清空${what}？这一步不能撤销。`)) return;
    setBusy(true);
    setError('');
    try {
      const res = await api.del<{ cleared: number }>(
        `collect/queue?dead=${tab === 'dead' ? '1' : '0'}`,
      );
      setNotice(`已清空 ${res.cleared} 条${what}`);
      await load();
      onChange?.();
    } catch (err) {
      setError(errorText(err, '清空失败'));
    } finally {
      setBusy(false);
    }
  }

  const rows = tab === 'dead' ? data?.dead ?? [] : data?.pending ?? [];

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-2">
        <button
          type="button"
          className={tab === 'pending' ? 'btn btn-primary' : 'btn btn-ghost'}
          onClick={() => setTab('pending')}
        >
          待采 {data?.pending.length ?? 0}
        </button>
        <button
          type="button"
          className={tab === 'dead' ? 'btn btn-primary' : 'btn btn-ghost'}
          onClick={() => setTab('dead')}
        >
          死信 {data?.dead.length ?? 0}
        </button>

        <span className="flex-1" />

        <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => void load()}>
          刷新
        </button>
        <button type="button" className="btn btn-ghost" disabled={busy || !data} onClick={() => void togglePause()}>
          {data?.paused ? '恢复消费' : '暂停消费'}
        </button>
        <button
          type="button" className="btn btn-ghost text-tomato"
          disabled={busy || rows.length === 0} onClick={() => void clear()}
        >
          清空{tab === 'dead' ? '死信' : '待采'}
        </button>
      </div>

      {data?.paused ? (
        <p className="rounded-chip bg-tile2 px-2 py-1 text-xs text-warn">
          消费已暂停：worker 不再取新任务，队列里的任务原样保留。
        </p>
      ) : null}
      {error ? <p className="text-xs break-all text-tomato">{error}</p> : null}
      {notice ? <p className="text-xs text-success">{notice}</p> : null}

      {/* 列表最多 12rem 高，条目少时跟着内容收缩 */}
      <div className="max-h-48 overflow-y-auto rounded-control bg-tile2">
        {rows.length === 0 ? (
          <p className="p-4 text-center text-xs text-fg3">
            {tab === 'dead' ? '没有死信' : '队列是空的'}
          </p>
        ) : (
          <ul>
            {rows.map((j, i) => (
              <li key={`${j.id}-${i}`} className="flex flex-col gap-1 border-b border-line/40 px-3 py-2 last:border-0">
                <span className="text-xs text-fg2">{describe(j)}</span>
                <span className="truncate text-mini text-fg3">
                  {j.source_url || j.raw || ''}
                  {j.attempts > 0 ? ` · 已重试 ${j.attempts} 次` : ''}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
