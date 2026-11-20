import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { useToast } from '@/components/ui/Toast';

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
  if (j.ids && j.ids.length > 0) return `指定 ${j.ids.length} 部 · 源 #${j.source_id}`;
  if (j.keyword) return `关键词「${j.keyword}」· ${j.pages} 页`;
  if (j.recent_hours > 0) {
    const label = j.recent_hours === 24 ? '当天' : j.recent_hours === 168 ? '本周' : `最近 ${j.recent_hours} 小时`;
    return `采${label} · ${j.pages} 页`;
  }
  return `全量 ${j.pages} 页`;
}

export function QueuePanel({ onChange }: { onChange?: () => void }) {
  const confirm = useConfirm();
  const toast = useToast();
  const [data, setData] = useState<Payload | null>(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [tab, setTab] = useState<'pending' | 'dead'>('pending');
  /*
   * 自动滚动与手动滚动会互相打架：用户往上翻看旧日志时，
   * 下一次刷新把视图拽回底部。暂停开关就是给这件事用的。
   */
  const [autoScroll, setAutoScroll] = useState(true);
  const scroller = useRef<HTMLDivElement | null>(null);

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

  // 错误与提示推右下角浮层：这一块已经是日志区，再插两块文字会把日志框顶走
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);

  // 新条目到达且没暂停时滚到底部（日志框的常规行为：最新的在最下面）
  useEffect(() => {
    const el = scroller.current;
    if (!el || !autoScroll) return;
    el.scrollTop = el.scrollHeight;
  }, [data, tab, autoScroll]);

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

      {/* 日志框：等宽字体 + 行号 + 深底，和运维在终端里看到的形态一致 */}
      <div className="rounded-control border border-line/40 bg-canvas">
        <div className="flex items-center gap-2 border-b border-line/40 px-3 py-1.5">
          <span className="h-1.5 w-1.5 rounded-full bg-tomato" />
          <span className="h-1.5 w-1.5 rounded-full bg-warn" />
          <span className="h-1.5 w-1.5 rounded-full bg-success" />
          <span className="ml-1 font-mono text-mini text-fg3">
            {tab === 'dead' ? 'collect:dead' : 'collect:queue'}
          </span>
          <span className="ml-auto font-mono text-mini text-fg3">{rows.length} 条</span>
          <button
            type="button"
            className="font-mono text-mini text-fg3 hover:text-fg"
            onClick={() => setAutoScroll((v) => !v)}
          >
            {autoScroll ? '‖ 暂停滚动' : '▶ 恢复滚动'}
          </button>
        </div>

        {/* h-56 是上限：队列再长也只占这么高，里面自己滚 */}
        <div ref={scroller} className="h-56 overflow-auto">

        {rows.length === 0 ? (
          <p className="px-3 py-6 text-center font-mono text-mini text-fg3">
            {tab === 'dead' ? '# 没有死信' : '# 队列是空的'}
          </p>
        ) : (
          <ol className="py-1">
            {rows.map((j, i) => (
              <li
                key={`${j.id}-${i}`}
                className="flex gap-2 px-3 py-1 font-mono text-mini leading-relaxed hover:bg-tile2/40"
              >
                <span className="w-6 shrink-0 select-none text-right text-fg3/60">{i + 1}</span>
                <span className="w-32 shrink-0 text-fg3">{j.enqueued_at || '—'}</span>
                <span className="min-w-0 flex-1">
                  <span className={tab === 'dead' ? 'text-tomato' : 'text-fg2'}>{describe(j)}</span>
                  {j.attempts > 0 ? (
                    <span className="text-warn">{` retry=${j.attempts}`}</span>
                  ) : null}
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
