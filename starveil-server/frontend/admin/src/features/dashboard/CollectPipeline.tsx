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
 * 同源的任务只留一条，并记下这个源还有几条在排队。
 *
 * `jobs` 是最近若干条任务，同一个源连着入队几次就会占满整块——
 * 三条里两条写着「排队中 hema.mnuk.cn」，看起来像重复入队。
 * 运营要判断的是「这个源堵了几条」，不是逐条读。
 */
function dedupeBySource(jobs: CollectJob[]): CollectJob[] {
  const seen = new Set<string>();
  const out: CollectJob[] = [];
  for (const job of jobs) {
    const host = hostOf(job.source_url);
    if (seen.has(host)) continue;
    seen.add(host);
    out.push(job);
  }
  return out;
}
/**
 * 一条正弦波路径，坐标空间固定 200×44（与 svg 的 viewBox 一致）。
 *
 * 三个参数决定"这条波现在长什么样"，而不只是换颜色：
 *   phase 两层错开，叠在一起才不会重合
 *   amp   振幅——空闲时压平（像一条缓流），采集时抬高（像在抽水）
 *   freq  频率——采集时更密，一眼能看出"抽得急"
 *
 * 只靠颜色区分状态是不够的：运营扫一眼这张卡时，先看到的是形状，
 * 其次才是那行小字。形状不变只换色，等于把唯一的强信号浪费了。
 */
function wavePath(phase: number, amp: number, freq: number): string {
  const height = 44;
  const mid = height / 2;
  const steps: string[] = [];
  for (let x = 0; x <= 200; x += 4) {
    // 越靠右振幅略大：波形从"入口"到"出口"逐渐张开，暗示流向
    const ramp = amp * (0.55 + (x / 200) * 0.45);
    const y = mid + Math.sin(x / freq + phase) * ramp;
    steps.push(`${x === 0 ? 'M' : 'L'}${x},${y.toFixed(1)}`);
  }
  return steps.join(' ');
}

export function CollectPipeline({ queue, jobs }: { queue: QueueStatus; jobs: CollectJob[] }) {
  // 运行中读 collect/status 的实时 worker 指针（queue.current），不从历史表 collect_job 猜：
  // 历史行一旦在进程异常重启时遗留 running，会导致仪表盘永久虚报"运行 1"。
  const running = queue.current ? 1 : 0;
  const pending = queue.queued + running;
  const busy = pending > 0;
  /*
   * 同一源的多条排队只留一条。
   *
   * 连着点几次采集时，队列里会堆着同一个源的若干任务，三条里两条都写着
   * 「排队中 hema.mnuk.cn」——看起来像重复入队，其实是不同批次。
   * 运营要判断的是"这个源堵了几条"，不是逐条读它们。
   */
  const recent = dedupeBySource(jobs).slice(0, 3);
  const queuedFor = (host: string) =>
    jobs.filter((j) => j.status === 'queued' && hostOf(j.source_url) === host).length;
  const lastImported = queue.last?.imported ?? 0;
  const lastAt = queue.last?.at ?? '';

  /*
   * 形态随状态变，不只是颜色：
   *   空闲  振幅 6、频率 26 —— 一条缓流
   *   采集  振幅 14、频率 13 —— 抽得急、起伏大
   * 两层再错开相位，叠起来才有"正在流动"的体积感。
   */
  const back = busy ? wavePath(0, 14, 13) : wavePath(0, 6, 26);
  const front = busy ? wavePath(1.9, 11, 17) : wavePath(1.6, 4.5, 31);
    /*
     * 单列（<768）时这张卡按内容堆叠，不参与拉伸。
     *
     * 两列及以上它能拿到 Tile 的剩余高度，波形 flex-1 撑成一块装饰；
     * 单列里 Tile 高度由内容决定，flex-1 拿不到空间，波形塌成 0 高，
     * 下面的「最近任务」直接叠上去——就是之前截图里那处重叠。
     */
    return (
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
          {/*
           * 「最近 +N」必须带时间。只写数字时运营无从判断它是刚采的
           * 还是几小时前的——而这个数直接影响他下一步会不会重复点采集。
           * 没采过就明说「暂无记录」，别用 +0 冒充。
           */}
          <span className="ml-auto font-mono text-mini font-bold tracking-wide text-fg3">
            {lastAt ? `最近 +${lastImported} · ${clockOf(lastAt)}` : '最近 暂无记录'}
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
            {recent.map((job) => {
              const host = hostOf(job.source_url);
              /*
               * 同一个源后面还排着几条：数字挂在主机名之后。
               * 连点几次采集时，队列里会堆着同一个源的多个批次，
               * 逐条读都是「排队中 hema.mnuk.cn」，看起来像重复入队。
               */
              const extra = queuedFor(host) - (job.status === 'queued' ? 1 : 0);
              return (
                <li key={job.id} className="flex items-center gap-1.5 font-mono text-mini font-semibold">
                  <span className={DOT[job.status] ?? DOT.queued} aria-hidden />
                  <span className="shrink-0 text-fg2">{LABEL[job.status] ?? job.status}</span>
                  <span className="min-w-0 flex-1 truncate text-fg3">
                    {host}
                    {extra > 0 ? <span className="text-fg3/70"> · 另有 {extra} 条</span> : null}
                  </span>
                  <span className="shrink-0 tabular text-fg3">{clockOf(job.started_at)}</span>
                  <span className="w-8 shrink-0 text-right tabular text-fg">
                    {job.imported > 0 ? `+${job.imported}` : ''}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </div>
  );
}
