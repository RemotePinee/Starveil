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

type QueueStatus = { pending?: unknown[]; paused?: boolean };

/** 环半径与周长：16 的 viewBox 里留 1.5px 描边空间。 */
const R = 6.5;
const CIRC = 2 * Math.PI * R;

export function RunStatus() {
  const backdrop = useQuery({
    queryKey: ['shell', 'backdrop-status'],
    queryFn: () => api.get<BackdropStatus>('backdrop/status', undefined, { silent: true }),
    refetchInterval: 5000,
    retry: false,
    staleTime: 4000,
    // 顶栏常驻轮询：不算用户操作，别让顶部进度条每 5 秒闪一次
    meta: { silent: true },
  });

  const queue = useQuery({
    queryKey: ['shell', 'collect-queue'],
    queryFn: () => api.get<QueueStatus>('collect/queue', undefined, { silent: true }),
    refetchInterval: 15000,
    // 没配 Redis 时这个接口直接报错，重试只会刷屏
    retry: false,
    staleTime: 12000,
    meta: { silent: true },
  });

  const pending = queue.data?.pending?.length ?? 0;
  const bd = backdrop.data;

  if (!bd?.running && pending === 0) return null;

  return (
    <div className="flex items-center gap-4 pr-1">
      {bd?.running ? (
        <Item
          to="/backdrop"
          label="补图"
          value={`${bd.stats.done}/${bd.stats.total}`}
          progress={bd.stats.total > 0 ? bd.stats.done / bd.stats.total : 0}
        />
      ) : null}
      {pending > 0 ? (
        <Item to="/collect" label="采集" value={String(pending)} calm={Boolean(queue.data?.paused)} />
      ) : null}
    </div>
  );
}

/** 一条状态：环形进度 + 名称 + 等宽数值。 */
function Item({
  to,
  label,
  value,
  progress,
  calm = false,
}: {
  to: '/backdrop' | '/collect';
  label: string;
  value: string;
  /** 0~1：传了画确定进度环，不传则画一段旋转的短弧 */
  progress?: number;
  calm?: boolean;
}) {
  const determinate = typeof progress === 'number';
  // 至少留 2%：进度极低时也要能看见环上有一点绿，否则像没启动
  const filled = determinate ? Math.max(0.02, Math.min(1, progress)) * CIRC : CIRC * 0.22;

  return (
    <Link
      to={to}
      title={`${label}进行中，点击查看`}
      className="group flex items-center gap-2 text-mini leading-none"
    >
      <svg width="16" height="16" viewBox="0 0 16 16" className="shrink-0" aria-hidden>
        <circle cx="8" cy="8" r={R} fill="none" stroke="currentColor" strokeOpacity="0.14" strokeWidth="1.5" />
        <g
          className={calm ? undefined : 'sf-ring-spin'}
          style={calm ? undefined : { transformOrigin: '8px 8px' }}
        >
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
      <span className="font-mono tabular-nums text-fg3/70 transition-colors group-hover:text-fg2">
        {value}
      </span>
    </Link>
  );
}
