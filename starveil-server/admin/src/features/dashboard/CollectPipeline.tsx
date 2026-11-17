import { Kicker } from '@/components/bento/Tile';
import type { CollectJob, QueueStatus } from './dashboard-types';

/**
 * 采集流水线。
 *
 * 主视觉是那条持续流动的波形：两层正弦线叠在一起，底层慢而暗、上层快而亮，
 * 相位错开一点，看起来像数据在管道里往右走。
 *
 * 波形本身就是状态指示器，不是数据快照：
 * - 空闲：不挂动画类，线静止且压到低透明度 —— "停着"一眼能看出来
 * - 有排队或在跑：挂 anim-flow，虚线滚动，上层提到全亮，流速也随之加快
 * 所以它比一根静止的柱状图更适合回答"现在到底动没动"。
 *
 * 动效全部用项目已有/本次新增在 global.css 的两个类（anim-rise / anim-flow），
 * 不在组件里写 keyframes。
 *
 * 实时轮询由外层 react-query 的 refetchInterval 负责（有任务 3 秒、空闲 20 秒），
 * 组件只管渲染，不自己起定时器。
 */

const DOT: Record<string, string> = {
  running: 'h-1.5 w-1.5 shrink-0 rounded-full bg-lime animate-pulse',
  queued: 'h-1.5 w-1.5 shrink-0 rounded-full bg-fg3/60',
  done: 'h-1.5 w-1.5 shrink-0 rounded-full bg-lime/70',
  failed: 'h-1.5 w-1.5 shrink-0 rounded-full bg-tomato',
};

const LABEL: Record<string, string> = {
  running: '采集中',
  queued: '排队中',
  done: '完成',
  failed: '失败',
};

/** `2026-11-16 14:32` → `14:32`；空值给 `--:--`，那列不会塌掉。 */
function clockOf(value: string): string {
  return value.length >= 16 ? value.slice(11, 16) : '--:--';
}

/** 只留主机名：完整 URL 会把中间那列挤没。 */
function hostOf(url: string): string {
  try {
    return new URL(url).hostname;
  } catch {
    return url.slice(0, 24) || '未知源';
  }
}

/**
 * 一条正弦波路径，坐标空间固定 200×44（与 svg 的 viewBox 一致）。
 *
 * phase 让两层波纹错开，叠在一起才不会重合。振幅取 7，
 * 在 44 的高度里留足上下留白，波形不会被裁边。
 */
function wavePath(phase: number): string {
  const height = 44;
  const mid = height / 2;
  const steps: string[] = [];
  for (let x = 0; x <= 200; x += 4) {
    const y = mid + Math.sin(x / 18 + phase) * 7;
    steps.push(`${x === 0 ? 'M' : 'L'}${x},${y.toFixed(1)}`);
  }
  return steps.join(' ');
}

export function CollectPipeline({ queue, jobs }: { queue: QueueStatus; jobs: CollectJob[] }) {
  const running = jobs.filter((job) => job.status === 'running').length;
  const pending = queue.queued + running;
  const busy = pending > 0;
  const recent = jobs.slice(0, 3);
  const lastImported = queue.last?.imported ?? 0;

  const back = wavePath(0);
  const front = wavePath(1.6);

  return (
    /*
     * 单列（<768）时这张卡按内容堆叠，不参与拉伸。
     *
     * 两列及以上它能拿到 Tile 的剩余高度，波形 flex-1 撑成一块装饰；
     * 单列里 Tile 高度由内容决定，flex-1 拿不到空间，波形塌成 0 高，
     * 下面的「最近任务」直接叠上去——就是之前截图里那处重叠。
     */
    <div className="flex flex-col md:min-h-0 md:flex-1">
      <div className="flex shrink-0 items-baseline gap-2">
        <Kicker dot={busy ? 'lime' : undefined}>采集流水线</Kicker>
        <span
          className={`ml-auto font-mono text-mini font-bold tracking-wide ${
            busy ? 'text-lime' : 'text-fg2'
          }`}
        >
          {!queue.enabled ? '未配置' : busy ? '实时' : '空闲'}
        </span>
      </div>

      {/*
       * 数字 + 波形 + 计数：整块占剩余空间，波形是其中唯一可伸缩的部分。
       * 卡片被拉高时波形变高（球面观感），被压低时先压波形、计数行不裁。
       */}
      <div className="flex flex-col border-t border-line/60 pt-2 md:min-h-0 md:flex-1">
        <div className="flex items-baseline gap-2">
          {/* key 随数值变化：重挂载才能重播 anim-rise，数字变一次上浮一次 */}
          <span
            key={pending}
            className="anim-rise font-sans text-4xl font-bold leading-none tracking-tighter tabular"
          >
            {pending}
          </span>
          <em className="font-sans text-xs font-bold not-italic text-fg3">待处理</em>
          <span className="ml-auto font-mono text-mini font-bold tracking-wide text-fg2">
            最近 +{lastImported}
          </span>
        </div>

        {/*
         * 波形在单列里不画：它是纯装饰，塞一条横带只会把「最近任务」
         * 挤下去，而那块才是运营真正要看的。两列及以上照常显示。
         */}
        <div
          className="relative mt-2 min-h-11 flex-1 overflow-hidden max-md:hidden"
          role="img"
          aria-label={
            busy
              ? `采集进行中：${queue.queued} 个排队、${running} 个在跑`
              : '采集空闲，当前没有排队或在跑的任务'
          }
        >
          <svg
            className="absolute inset-0 h-full w-full"
            viewBox="0 0 200 44"
            preserveAspectRatio="none"
            aria-hidden
          >
            <path
              d={back}
              fill="none"
              className={`stroke-lime/30 ${busy ? 'anim-flow anim-flow-slow' : ''}`}
            />
          </svg>
          <svg
            className="absolute inset-0 h-full w-full"
            viewBox="0 0 200 44"
            preserveAspectRatio="none"
            aria-hidden
          >
            <path
              d={front}
              fill="none"
              strokeWidth={1.5}
              strokeLinecap="round"
              className={`anim-flow ${busy ? 'anim-flow-fast stroke-lime' : 'anim-flow-idle stroke-lime/45'}`}
            />
          </svg>
        </div>

        <div className="mt-1 flex items-baseline gap-2 font-mono text-mini font-semibold tracking-wide text-fg2">
          <span>
            排队 <b className="text-fg2">{queue.queued}</b>
          </span>
          <span aria-hidden className="text-fg3/40">
            ·
          </span>
          <span>
            运行 <b className={running > 0 ? 'text-lime' : 'text-fg2'}>{running}</b>
          </span>
          <span aria-hidden className="text-fg3/40">
            ·
          </span>
          <span>
            死信 <b className={queue.dead > 0 ? 'text-tomato' : 'text-fg2'}>{queue.dead}</b>
          </span>
        </div>
      </div>

      {/*
       * 任务区不参与拉伸：它只有 3 条，flex-1 会让列表下方留一片空白。
       * 多余的高度全部给上面的波形（那是纯装饰，拉高只会更好看）。
       */}
      <div className="mt-3 flex flex-none flex-col border-t border-line/60 pt-2">
        <div className="font-mono text-mini font-bold tracking-wide text-fg2">最近任务</div>

        {recent.length === 0 ? (
          <div className="flex flex-1 items-center justify-center">
            <p className="font-mono text-mini font-semibold text-fg3/60">暂无记录</p>
          </div>
        ) : (
          <ul className="mt-2 flex flex-col gap-2">
            {recent.map((job) => (
              <li key={job.id} className="flex items-center gap-1.5 font-mono text-mini font-semibold">
                <span className={DOT[job.status] ?? DOT.queued} aria-hidden />
                <span className="shrink-0 text-fg2">{LABEL[job.status] ?? job.status}</span>
                <span className="min-w-0 flex-1 truncate text-fg3">{hostOf(job.source_url)}</span>
                <span className="shrink-0 tabular text-fg3">{clockOf(job.started_at)}</span>
                <span className="w-8 shrink-0 text-right tabular text-fg">
                  {job.imported > 0 ? `+${job.imported}` : ''}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
