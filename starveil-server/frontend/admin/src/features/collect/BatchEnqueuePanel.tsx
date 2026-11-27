import { useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useToast } from '@/components/ui/Toast';

/**
 * 批量入队：把一个采集源拆成多条任务，喂给并发 worker。
 *
 * 为什么需要它：源站单页 14~28 秒（页码越深越慢），只有把工作拆开，并发才有意义。
 * 手工对着几十个分类点、或自己算页码区间，运营做不了；而两条任务采同一段页码
 * 会互相 upsert 同一批片，直接撞死锁。所以拆法只有两种，都由后端保证不重叠：
 *
 *   - 按分类：每个源分类一条任务（苹果CMS 的 t，各翻各的）
 *   - 按区间：把 [起始页, 结束页] 均分成 N 段，每段一条任务
 *
 * 两块各是一张内嵌卡：标题 + 一句说明 + 句子式参数 + 右下角动作按钮。
 * 之前把两组控件平铺成两行、按钮甩到最右，读的人要靠猜才知道按钮管哪一组。
 */
type RemoteType = { type_id: string; type_name: string; bound?: boolean; imported?: number };

const EMPTY_TYPES: RemoteType[] = [];

export function BatchEnqueuePanel({ sourceID }: { sourceID: string }) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  /*
   * 二选一：两种拆法扫的是同一批片，同时开会重复入库、还会抢同一批行的锁。
   * 后端入队时会再拦一次（接口能被直接调），这里的分段控件只是为了不让人先走错路。
   */
  const [mode, setMode] = useState<'types' | 'range'>('types');

  /*
   * 分类选择：默认勾选「已绑定」的那些，未绑定的置灰不可选。
   *
   * 未绑定的分类即使入队也全被丢（worker 侧 errUnbound 整条跳过），
   * 让它可选等于让运营白等几小时；所以这里直接把绑定关系作为可选范围。
   */
  const [selected, setSelected] = useState<Set<number>>(new Set());
  // 按分类
  const [pagesPerType, setPagesPerType] = useState('0');
  // 按区间
  const [pageFrom, setPageFrom] = useState('1');
  const [pageTo, setPageTo] = useState('');
  const [shards, setShards] = useState('4');

  const disabled = busy || sourceID === '';

  const typesQuery = useQuery({
    queryKey: ['collect', 'types', sourceID],
    queryFn: async () => (
      await api.get<{ list: RemoteType[] }>(`collect/types?source_id=${sourceID}`, undefined, { silent: true })
    ).list ?? EMPTY_TYPES,
    enabled: sourceID !== '',
    staleTime: 30_000,
    meta: { silent: true },
  });

  const types = typesQuery.data ?? EMPTY_TYPES;
  const boundIDs = useMemo(
    () => new Set(types.filter((t) => Boolean(t.bound)).map((t) => Number(t.type_id))),
    [types],
  );
  const loadingTypes = typesQuery.isLoading;

  useEffect(() => {
    setSelected(new Set(boundIDs));
  }, [sourceID, boundIDs]);

  function toggleType(id: number) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  const refreshQueue = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['collect', 'status'] }),
    queryClient.invalidateQueries({ queryKey: ['collect', 'queue'] }),
    queryClient.invalidateQueries({ queryKey: ['shell', 'collect-current'] }),
  ]);

  async function byTypes() {
    setBusy(true);
    try {
      const res = await api.post<{ queued: number }>('collect/enqueue-types', {
        source_id: Number(sourceID),
        pages: Number(pagesPerType) || 0,
        type_ids: [...selected],
      });
      toast.success(`已按分类入队 ${res.queued} 条（每个分类一条，互不重叠）`);
      void refreshQueue();
    } catch (err) {
      toast.error(errorText(err, '按分类入队失败'));
    } finally {
      setBusy(false);
    }
  }

  async function byRange() {
    setBusy(true);
    try {
      const res = await api.post<{ queued: number; shard_size: number }>('collect/enqueue-range', {
        source_id: Number(sourceID),
        page_from: Number(pageFrom) || 1,
        page_to: Number(pageTo) || 0,
        shards: Number(shards) || 1,
      });
      toast.success(`已分成 ${res.queued} 段入队（每段 ${res.shard_size} 页）`);
      void refreshQueue();
    } catch (err) {
      toast.error(errorText(err, '按区间入队失败'));
    } finally {
      setBusy(false);
    }
  }

  /*
   * 输入框必须包一层定宽 div：.ctl 自己带 `width:100%`，而且样式表里它排在
   * 工具类之后，`w-14` 之类压不过它——直接在 flex 行里放 input 会把整行撑开。
   */
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-baseline gap-2">
        <span className="text-mini font-medium text-fg">批量入队</span>
        <span className="min-w-0 truncate text-kicker text-fg3">拆成多条任务并行跑，并发才有意义</span>
      </div>

      {/* 两种拆法互斥：同一时间只能选一种，选中哪张卡就入哪一套 */}
      <div className="flex items-center gap-1.5">
        <button
          type="button"
          className={`btn btn-sm ${mode === 'types' ? 'btn-primary' : 'btn-ghost'}`}
          onClick={() => setMode('types')}
        >
          按分类
        </button>
        <button
          type="button"
          className={`btn btn-sm ${mode === 'range' ? 'btn-primary' : 'btn-ghost'}`}
          onClick={() => setMode('range')}
        >
          按页码
        </button>
        <span className="min-w-0 truncate text-kicker text-fg3">两种拆法只能选一种</span>
      </div>

      {/* 一、按源分类 */}
      {mode === 'types' ? <div className="rounded-control border border-line/40 bg-canvas p-3">
        <div className="flex items-center gap-2">
          <span className="text-xs font-medium text-fg">按分类</span>
          <span className="min-w-0 truncate text-kicker text-fg3">每个源分类一条任务，互不重叠</span>
        </div>
        {/* 采哪些分类：只列源站分类，未绑定的置灰——绑不上的分类入队也全被丢弃 */}
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <span className="text-kicker text-fg3">
            已选 {selected.size} · 已绑定 {boundIDs.size} · 共 {types.length}
          </span>
          <span className="flex-1" />
          <button
            type="button"
            className="btn btn-sm btn-ghost"
            onClick={() => setSelected(new Set(boundIDs))}
          >
            全选已绑定
          </button>
          <button
            type="button"
            className="btn btn-sm btn-ghost"
            disabled={selected.size === 0}
            onClick={() => setSelected(new Set())}
          >
            清空
          </button>
        </div>
        <div className="mt-1.5 max-h-40 overflow-auto rounded-control border border-line/40">
          {loadingTypes ? (
            <p className="px-2 py-3 text-center text-kicker text-fg3">加载分类…</p>
          ) : types.length === 0 ? (
            <p className="px-2 py-3 text-center text-kicker text-fg3">没有取到源站分类，先点「拉取源站分类」</p>
          ) : (
            types.map((t) => {
              const id = Number(t.type_id);
              const bound = t.bound;
              const checked = bound && selected.has(id);
              return (
                <label
                  key={t.type_id}
                  className={`flex items-center gap-2 px-2 py-1 text-mini ${
                    bound ? 'cursor-pointer text-fg2 hover:bg-tile2' : 'cursor-not-allowed text-fg3 opacity-60'
                  }`}
                >
                  <input
                    type="checkbox"
                    className="accent-lime"
                    disabled={!bound}
                    checked={checked}
                    onChange={() => toggleType(id)}
                  />
                  <span className="min-w-0 flex-1 truncate">{t.type_name}</span>
                  {/* 已入库数量：判断这个分类值不值得再跑一轮的直接依据 */}
                  <span className="shrink-0 font-mono text-kicker text-fg3">
                    已入库 {(t.imported ?? 0).toLocaleString()}
                  </span>
                  <span className="shrink-0 font-mono text-kicker text-fg3">#{t.type_id}</span>
                  {bound ? null : <span className="shrink-0 text-kicker text-fg3">未绑定</span>}
                </label>
              );
            })
          )}
        </div>
        <div className="mt-2 flex items-center gap-1.5">
          <span className="shrink-0 text-kicker text-fg3">每类采</span>
          <div className="w-14 shrink-0">
            <input
              className="ctl text-center"
              inputMode="numeric"
              aria-label="每个分类页数"
              value={pagesPerType}
              onChange={(e) => setPagesPerType(e.target.value)}
            />
          </div>
          <span className="min-w-0 truncate text-kicker text-fg3">页 · 0 表示跑到该分类末尾</span>
        </div>
        <div className="mt-2 flex justify-end">
          <button
            type="button"
            className="btn btn-sm btn-primary whitespace-nowrap"
            disabled={disabled || selected.size === 0}
            onClick={() => void byTypes()}
          >
            {busy ? '提交中…' : `入队 ${selected.size} 个分类`}
          </button>
        </div>
      </div> : null}

      {/* 二、按页码区间均分 */}
      {mode === 'range' ? <div className="rounded-control border border-line/40 bg-canvas p-3">
        <div className="flex items-center gap-2">
          <span className="text-xs font-medium text-fg">按页码</span>
          <span className="min-w-0 truncate text-kicker text-fg3">把一段页码均分，多段同时跑</span>
        </div>
        <div className="mt-2 flex items-center gap-1.5">
          <span className="shrink-0 text-kicker text-fg3">第</span>
          <div className="w-14 shrink-0">
            <input
              className="ctl text-center"
              inputMode="numeric"
              aria-label="起始页"
              value={pageFrom}
              onChange={(e) => setPageFrom(e.target.value)}
            />
          </div>
          <span className="shrink-0 text-kicker text-fg3">→</span>
          <div className="w-14 shrink-0">
            <input
              className="ctl text-center"
              inputMode="numeric"
              aria-label="结束页"
              placeholder="结束"
              value={pageTo}
              onChange={(e) => setPageTo(e.target.value)}
            />
          </div>
          <span className="shrink-0 text-kicker text-fg3">页，均分</span>
          <div className="w-12 shrink-0">
            <input
              className="ctl text-center"
              inputMode="numeric"
              aria-label="分片数"
              value={shards}
              onChange={(e) => setShards(e.target.value)}
            />
          </div>
          <span className="min-w-0 truncate text-kicker text-fg3">份（≤8）</span>
        </div>
        <div className="mt-2 flex justify-end">
          <button
            type="button"
            className="btn btn-sm btn-ghost whitespace-nowrap"
            disabled={disabled}
            onClick={() => void byRange()}
          >
            按区间分段入队
          </button>
        </div>
      </div> : null}
    </div>
  );
}
