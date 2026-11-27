import { useEffect, useRef, useState } from 'react';

/** 运行中的采集任务（与 collect/active 返回一致，只取展示需要的字段）。 */
export type ActiveJob = {
  id: number;
  pages: number;
  pages_done: number;
  imported: number;
  updated: number;
};

/** 最多同时显示几个任务标签；再多就收进「+N」里。 */
const MAX_TABS = 8;

/**
 * 并发采集时的任务标签：一条任务一个药丸，点哪个看哪个的日志。
 *
 * 规则（并发 9 条也要能看全）：
 *  - 前 8 个位置放任务；第 9 条起收进末尾的「+N」药丸里；
 *  - 点「+N」展开溢出列表，选中哪条就把它钉到第 8 个位置，
 *    原来第 8 个自动退回避溢出列表（可见的永远是 8 个，位置固定不跳动）；
 *  - 当前选中的标签高亮，日志框按选中任务切换（翻转入场由外层 key 驱动）。
 */
export function LogJobTabs({
  jobs,
  selected,
  onSelect,
}: {
  jobs: ActiveJob[];
  selected: number;
  onSelect: (id: number) => void;
}) {
  // 被钉住的任务：默认没有，溢出后由用户点选决定
  const [pinned, setPinned] = useState<number | null>(null);
  const [open, setOpen] = useState(false);
  const boxRef = useRef<HTMLDivElement | null>(null);

  // 钉住的任务跑完了就清掉，否则它会一直占着第 8 个位置显示一条不存在的任务
  useEffect(() => {
    if (pinned !== null && !jobs.some((j) => j.id === pinned)) setPinned(null);
  }, [jobs, pinned]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, [open]);

  const head = jobs.slice(0, MAX_TABS);
  const pinnedJob = pinned !== null ? jobs.find((j) => j.id === pinned) : undefined;
  // 钉住的换进第 8 个位置；它本来就在前 8 里就保持原样
  if (pinnedJob && !head.some((j) => j.id === pinnedJob.id)) head[MAX_TABS - 1] = pinnedJob;
  const visible = head.filter((j): j is ActiveJob => Boolean(j));
  const visibleIDs = new Set(visible.map((j) => j.id));
  const overflow = jobs.filter((j) => !visibleIDs.has(j.id));

  if (jobs.length === 0) return null;

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {visible.map((j) => {
        const pct = j.pages > 0 ? Math.min(100, (j.pages_done / j.pages) * 100) : 0;
        const activeTab = j.id === selected;
        return (
          <button
            key={j.id}
            type="button"
            onClick={() => onSelect(j.id)}
            className={`group relative flex items-center gap-1.5 overflow-hidden rounded-pill border py-1 pl-2 pr-2.5 text-mini leading-none transition-colors duration-[var(--sf-motion-fast)] ease-[var(--sf-ease-out)] ${
              activeTab
                ? 'border-lime/40 bg-tile text-fg'
                : 'border-line/40 bg-tile2 text-fg3 hover:border-line hover:text-fg2'
            }`}
            title={`任务 #${j.id} · 第 ${j.pages_done}/${j.pages || '?'} 页`}
          >
            <span className="font-mono tabular-nums">#{j.id}</span>
            <span className="font-mono tabular-nums opacity-70">
              {j.pages > 0 ? `${j.pages_done}/${j.pages}` : j.pages_done}
            </span>
            {/* 进度条压在药丸底边：不额外占高度，也不影响文字基线 */}
            <span
              aria-hidden
              className={`absolute inset-x-0 bottom-0 h-0.5 ${activeTab ? 'bg-lime' : 'bg-line/40'}`}
              style={{ width: `${pct}%` }}
            />
          </button>
        );
      })}

      {overflow.length > 0 ? (
        <div ref={boxRef} className="relative">
          <button
            type="button"
            className={`flex items-center gap-1 rounded-pill border border-line/40 bg-tile2 py-1 px-2.5 text-mini leading-none transition-colors duration-[var(--sf-motion-fast)] ease-[var(--sf-ease-out)] ${
              open ? 'text-fg' : 'text-fg3 hover:text-fg2'
            }`}
            onClick={() => setOpen((v) => !v)}
            title={`还有 ${overflow.length} 个任务没显示`}
          >
            +{overflow.length}
          </button>
          {open ? (
            <div className="absolute top-full left-0 z-30 mt-1.5 w-56 overflow-hidden rounded-tile border border-line/40 bg-tile shadow-pop">
              <p className="border-b border-soft px-2.5 py-1.5 text-kicker text-fg3">
                点一条换到第 {MAX_TABS} 个位置
              </p>
              <div className="max-h-52 overflow-auto">
                {overflow.map((j) => (
                  <button
                    key={j.id}
                    type="button"
                    className="flex w-full items-center gap-2 px-2.5 py-1.5 text-left text-mini text-fg2 hover:bg-tile2"
                    onClick={() => {
                      setPinned(j.id);
                      onSelect(j.id);
                      setOpen(false);
                    }}
                  >
                    <span className="font-mono tabular-nums text-fg3">#{j.id}</span>
                    <span className="font-mono tabular-nums">
                      {j.pages > 0 ? `${j.pages_done}/${j.pages}` : j.pages_done}
                    </span>
                    <span className="ml-auto text-kicker text-fg3">更新 {j.updated ?? 0}</span>
                  </button>
                ))}
              </div>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
