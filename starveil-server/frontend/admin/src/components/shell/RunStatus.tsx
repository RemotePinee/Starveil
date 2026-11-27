import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { api } from '@/lib/api';

/**
 * 顶栏的运行状态。
 *
 * 形态是一个 16px 的环形进度 + 一行数字：不做胶囊、不做边框、不做底色，
 * 圆环本身就是唯一的图形元素——进度靠弧长表达，不靠文字复述。
 *
 * 两种状态共用一种环，靠「有没有分母」区分：
 *   补图（有总量）→ 确定进度环，弧长 = done / total，静止
 *   采集（无总量）→ 一段 22% 的短弧在转，表示还在动
 * 暂停时环转灰并停转，一眼能分清「卡住」和「在跑」。
 *
 * 轮询走 silent，不触发顶部那条全局进度条——否则每 5 秒亮一下，比状态本身还吵。
 */

type BackdropStatus = {
  running: boolean;
  stats: { total: number; done: number; pending: number };
};

/**
 * 采集任务状态的形状（接口 collect/current）。
 *
 * 必须读这个而不是 collect/queue 的 pending：BRPOP 一取走任务队列就空了，
 * 「排 0 条」不代表没在采——用 pending 判断的结果是采集中顶栏一片空白。
 */
type CollectCurrent = {
  queued: number;
  paused: boolean;
  job: { pages: number; pages_done: number; status: string } | null;
};

/** 环半径与周长：16 的 viewBox 里留 1.5px 描边空间。 */
const R = 6.5;
const CIRC = 2 * Math.PI * R;

export function RunStatus() {
  const backdrop = useQuery({
    queryKey: ['shell', 'backdrop-status'],
    queryFn: () => api.get<BackdropStatus>('backdrop/status', undefined, { silent: true }),
    // 运行中 4 秒跟进进度，空闲降到 30 秒，减少全局壳的无效轮询请求。
    refetchInterval: (q) => (q.state.data?.running ? 4000 : 30_000),
    retry: false,
    staleTime: 4000,
    // 顶栏常驻轮询：不算用户操作，别让顶部进度条每 5 秒闪一次
    meta: { silent: true },
  });

  const queue = useQuery({
    queryKey: ['shell', 'collect-current'],
    queryFn: () => api.get<CollectCurrent>('collect/current', undefined, { silent: true }),
    // 采集运行或排队时 4 秒刷新，空闲时放宽到 15 秒。
    refetchInterval: (q) => (q.state.data?.job || (q.state.data?.queued ?? 0) > 0 ? 4000 : 15_000),
    // 没配 Redis 时这个接口直接报错，重试只会刷屏
    retry: false,
    staleTime: 4000,
    meta: { silent: true },
  });

  const cur = queue.data;
  const job = cur?.job ?? null;
  const queued = cur?.queued ?? 0;
  const bd = backdrop.data;

  if (!bd?.running && !job && queued === 0) return null;

  /*
   * 药丸标签：整块可点，点了直接切到对应页面（补图 / 采集）。
   *
   * 为什么做成药丸而不是一行小字：它是顶栏里唯一的"正在跑什么"入口，
   * 一行灰字既不像入口、也没有点击范围（鼠标要正好落在字上才中）。
   * 药丸有border+底色，hover 抬起，点击区域等于整个胶囊。
   */
  return (
    <div className="flex items-center gap-2 pr-1">
      {bd?.running ? (
        <Pill
          to="/backdrop"
          label="补图"
          value={`${bd.stats.done}/${bd.stats.total}`}
          progress={bd.stats.total > 0 ? bd.stats.done / bd.stats.total : 0}
        />
      ) : null}
      {/* 正在跑显示页进度，只排队显示队列长度：两者都是"有活干"，但含义不同 */}
      {job ? (
        <Pill
          to="/collect"
          label="采集"
          value={job.pages > 0 ? `${job.pages_done}/${job.pages}` : String(job.pages_done)}
          progress={job.pages > 0 ? job.pages_done / job.pages : 0}
          calm={cur?.paused}
          hint={queued > 0 ? `另有 ${queued} 条排队` : undefined}
        />
      ) : queued > 0 ? (
        <Pill to="/collect" label="采集" value={`排队 ${queued}`} calm={cur?.paused} />
      ) : null}
    </div>
  );
}

/**
 * 顶栏状态药丸：进度环 + 名称 + 数值，整块是链接。
 *
 * - 可点：点了切到对应页面（补图 / 采集），点击区域是整颗胶囊而不是一行字
 * - 有底有描边：顶栏其它元素都是按钮/图标，纯文字读起来不像入口
 * - hover 抬 1px + 描边变亮：给"这里能按"的反馈，动效走 --sf-duration
 */
function Pill({
  to,
  label,
  value,
  progress,
  calm = false,
  hint,
}: {
  to: '/backdrop' | '/collect';
  label: string;
  value: string;
  /** 0~1：传了画确定进度环，不传则画一段旋转的短弧 */
  progress?: number;
  calm?: boolean;
  hint?: string;
}) {
  const determinate = typeof progress === 'number';
  // 至少留 2%：进度极低时也要能看见环上有一点绿，否则像没启动
  const filled = determinate ? Math.max(0.02, Math.min(1, progress)) * CIRC : CIRC * 0.22;

  return (
    <Link
      to={to}
      title={hint ? `${label}进行中，点击查看（${hint}）` : `${label}进行中，点击查看`}
      className="group flex items-center gap-1.5 rounded-pill border border-line/50 bg-tile2 py-1 pl-2 pr-2.5 text-mini leading-none transition-colors duration-[var(--sf-motion-fast)] ease-[var(--sf-ease-out)] hover:border-line hover:bg-tile"
    >
      <svg width="16" height="16" viewBox="0 0 16 16" className="shrink-0" aria-hidden>
        <circle cx="8" cy="8" r={R} fill="none" stroke="currentColor" strokeOpacity="0.14" strokeWidth="1.5" />
        <g className={calm ? undefined : 'sf-ring-spin'} style={calm ? undefined : { transformOrigin: '8px 8px' }}>
          <circle
            cx="8"
            cy="8"
            r={R}
            fill="none"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeDasharray={`${filled} ${CIRC}`}
            transform="rotate(-90 8 8)"
            className={calm ? 'text-fg3' : 'text-lime'}
            stroke="currentColor"
          />
        </g>
      </svg>
      <span className="text-fg3 transition-colors group-hover:text-fg">{label}</span>
      <span className="font-mono tabular-nums text-fg2 transition-colors group-hover:text-fg">
        {value}
      </span>
    </Link>
  );
}
