/**
 * 补图日志：等宽滚动区，最新的在最下面。
 *
 * 为什么单独一个文件：自动滚动与「用户上翻时别把视图拽回去」这套状态
 * 跟配置表单没有关系，混在一页里会让人以为勾选分类会影响日志。
 */
import { useEffect, useRef, useState } from 'react';

export type LogLine = { n: number; t: string; msg: string };

export function LogPanel({ lines, running }: { lines: LogLine[]; running: boolean }) {
  /*
   * 用户往上翻旧日志时，下一次轮询不该把视图拽回底部——
   * 暂停开关就是给这件事用的（与采集页的队列日志同一套行为）。
   */
  const [autoScroll, setAutoScroll] = useState(true);
  const scroller = useRef<HTMLDivElement | null>(null);

  // 新行到达且没暂停时滚到底：日志框的常规行为
  useEffect(() => {
    const el = scroller.current;
    if (!el || !autoScroll) return;
    el.scrollTop = el.scrollHeight;
  }, [lines, autoScroll]);

  return (
    <div className="rounded-control border border-line/40 bg-canvas">
      <div className="flex items-center gap-2 border-b border-line/40 px-3 py-1.5">
        <span className={`h-1.5 w-1.5 rounded-full ${running ? 'bg-lime' : 'bg-fg3'}`} />
        <span className="font-mono text-mini text-fg3">backdrop</span>
        <span className="flex-1" />
        <span className="font-mono text-mini text-fg3">{lines.length} 条</span>
        <button
          type="button"
          className="font-mono text-mini text-fg3 hover:text-fg"
          onClick={() => setAutoScroll((v) => !v)}
        >
          {autoScroll ? '‖ 暂停滚动' : '▶ 恢复滚动'}
        </button>
      </div>

      {/* h-64 是上限：日志再长也只占这么高，里面自己滚 */}
      <div ref={scroller} className="h-64 overflow-auto">
        {lines.length === 0 ? (
          <p className="px-3 py-6 text-center font-mono text-mini text-fg3"># 还没有日志</p>
        ) : (
          <ol className="py-1">
            {lines.map((line) => (
              <li
                key={line.n}
                className="flex gap-2 px-3 py-0.5 font-mono text-mini leading-relaxed hover:bg-tile2/40"
              >
                <span className="w-10 shrink-0 select-none text-right text-fg3/60">{line.n}</span>
                <span className="shrink-0 text-fg3">{line.t}</span>
                <span className="min-w-0 flex-1 text-fg2">{line.msg}</span>
              </li>
            ))}
          </ol>
        )}
      </div>
    </div>
  );
}
