import { useEffect, useState } from 'react';
import { BigNumber, Kicker, Tile } from '@/components/bento/Tile';
import { ApiError, AuthError, api } from '@/lib/api';

type Overview = {
  vod_total: number;
  vod_today: number;
  episode_total: number;
  account_total: number;
  account_today: number;
  order_today: number;
  amount_today: number;
  pending_review: number;
};

/** 柱子来自 /overview/trend（最近 14 天每日剧集入库），无数据时给一条基线。 */
type TrendPoint = { day: string; vods: number; episodes: number };

const BAR_BG: Record<string, string> = {
  f: 'bg-ink/85',
  m: 'bg-tomato',
  n: 'bg-ink/15',
};

type LatestVod = { id: number; name: string; poster?: string };
type QueueStatus = { enabled: boolean; queued: number; dead: number; last?: { imported?: number } };

/**
 * 运营总览 —— 与昨晚拍板的 Bento v3 稿一一对应。
 *
 * 上带 1.55fr：主格（今日可上架，青柠底）/ 播放趋势（面积图）/ 三段堆叠指标
 * 下带 1fr  ：采集流水线 / 最近入库海报行 / 待处理清单
 */
export function DashboardPage() {
  const [stats, setStats] = useState<Overview | null>(null);
  const [trend, setTrend] = useState<TrendPoint[]>([]);
  const [latest, setLatest] = useState<LatestVod[]>([]);
  const [queue, setQueue] = useState<QueueStatus>({ enabled: false, queued: 0, dead: 0 });

  useEffect(() => {
    void api
      .get<Overview>('overview')
      .then(setStats)
      .catch((err) => {
        // 未登录由外壳统一处理；其它错误保持 0，不弹窗打断浏览
        if (err instanceof AuthError || err instanceof ApiError) return;
      });
    void api
      .get<{ list: TrendPoint[] }>('overview/trend?days=14')
      .then((res) => setTrend(res.list ?? []))
      .catch(() => undefined);
    void api
      .get<{ list: LatestVod[] }>('vods/list?limit=5')
      .then((res) => setLatest(res.list ?? []))
      .catch(() => undefined);
    void api
      .get<QueueStatus>('collect/status')
      .then(setQueue)
      .catch(() => undefined);
  }, []);

  const peak = Math.max(1, ...trend.map((t) => t.episodes));
  const bars = (trend.length > 0 ? trend : [{ day: '—', vods: 0, episodes: 0 }]).map((t, i, all) => ({
    day: t.day,
    episodes: t.episodes,
    h: Math.max(6, Math.round((t.episodes / peak) * 92)),
    kind: i >= all.length - 2 ? 'm' : 'f',
  }));

  const vodToday = stats?.vod_today ?? 0;
  const pending = stats?.pending_review ?? 0;
  const episodes = stats?.episode_total ?? 0;
  const orderToday = stats?.order_today ?? 0;
  const vodTotal = stats?.vod_total ?? 0;

  return (
    <div className="bento">
      {/* 主格：青柠底，大数字 + 柱状分布 */}
      <Tile tone="lime" className="lg:col-span-4 lg:row-start-1">
        <Kicker>今天能上架</Kicker>
        <div className="mt-4 flex items-baseline">
          <span className="font-sans text-6xl font-bold leading-none tracking-tighter tabular">{vodToday}</span>
          <em className="ml-1 font-sans text-xs font-bold not-italic opacity-50">部</em>
        </div>

        <div className="mt-4 flex min-h-0 flex-1 items-end gap-1">
          {bars.map((bar, i) => (
            <i
              key={i}
              title={`${bar.day}：${bar.episodes} 集`}
              className={`min-h-1 flex-1 rounded-sm ${BAR_BG[bar.kind]}`}
              style={{ height: `${bar.h}%` }}
            />
          ))}
        </div>

        <div className="mt-3 flex items-baseline gap-2 font-mono text-xs font-semibold tracking-wide text-ink/55">
          <b className="font-bold text-tomato">{pending} 条待处理</b>
          <span>· 今日入库 {vodToday} 部</span>
        </div>
      </Tile>

      {/* 播放趋势：面积图 + 横轴 */}
      <Tile className="lg:col-span-5 lg:row-start-1">
        <Kicker dot="lime">今日订单</Kicker>
        <div className="mt-3 flex items-baseline">
          <span className="font-sans text-3xl font-bold leading-none tracking-tighter tabular">{orderToday}</span>
          <em className="ml-1 font-sans text-xs font-bold not-italic opacity-50">次</em>
        </div>

        <div className="mt-2 flex min-h-0 flex-1 flex-col">
          <svg viewBox="0 0 320 120" preserveAspectRatio="none" className="min-h-0 w-full flex-1">
            <defs>
              <linearGradient id="playGrad" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="var(--sf-lime)" stopOpacity="0.28" />
                <stop offset="100%" stopColor="var(--sf-lime)" stopOpacity="0" />
              </linearGradient>
            </defs>
            <g stroke="var(--sf-line)" strokeWidth="1">
              <line x1="0" y1="30" x2="320" y2="30" />
              <line x1="0" y1="60" x2="320" y2="60" />
              <line x1="0" y1="90" x2="320" y2="90" />
            </g>
            <path
              d="M0,96 C36,90 56,58 92,64 C128,70 144,32 182,36 C220,40 240,16 320,20 L320,120 L0,120Z"
              fill="url(#playGrad)"
            />
            <path
              d="M0,96 C36,90 56,58 92,64 C128,70 144,32 182,36 C220,40 240,16 320,20"
              fill="none"
              stroke="var(--sf-lime)"
              strokeWidth="2"
              strokeLinecap="round"
            />
          </svg>
          <div className="flex justify-between pt-2 font-mono text-xs font-bold tracking-widest text-fg3">
            {['-7D', '-5D', '-3D', '-1D', 'TODAY'].map((label) => (
              <span key={label}>{label}</span>
            ))}
          </div>
        </div>
      </Tile>

      {/* 三段堆叠指标 */}
      <Tile className="lg:col-span-3 lg:row-start-1">
        <div className="flex flex-1 flex-col justify-between gap-2">
          <div className="flex flex-1 flex-col justify-center gap-1 rounded-control bg-tile2 px-3 py-2">
            <Kicker>在架影片</Kicker>
            <BigNumber value={String(vodTotal)} unit="部" size="sm" />
            <div className="font-mono text-xs font-semibold text-fg3">{episodes} 集</div>
          </div>
          <div className="flex flex-1 flex-col justify-center gap-1 rounded-control bg-tile2 px-3 py-2">
            <Kicker dot="tomato">待审核</Kicker>
            <BigNumber value={String(pending)} unit="条" size="sm" tone="danger" />
            <div className="font-mono text-xs font-semibold text-fg3">评论与留言待处理</div>
          </div>
          <div className="flex flex-1 flex-col justify-center gap-1 rounded-control bg-tile2 px-3 py-2">
            <Kicker>今日收入</Kicker>
            <BigNumber value={`¥${(stats?.amount_today ?? 0).toFixed(2)}`} size="sm" />
            <div className="font-mono text-xs font-semibold text-fg3">{orderToday} 笔已支付订单</div>
          </div>
        </div>
      </Tile>

      {/* 采集流水线 */}
      <Tile className="lg:col-span-4 lg:row-start-2">
        <Kicker dot="lime">采集流水线</Kicker>
        <div className="mt-3 grid min-h-0 flex-1 grid-cols-4 gap-3">
          {[
            { label: '排队', count: queue.queued, bad: false },
            { label: '死信', count: queue.dead, bad: queue.dead > 0 },
            { label: '上次入库', count: queue.last?.imported ?? 0, bad: false },
            { label: '待审', count: pending, bad: pending > 0 },
          ].map((stage) => (
            <div key={stage.label} className="flex flex-col justify-end gap-2">
              <div className={`font-sans text-xl font-bold tracking-tight tabular ${stage.bad ? 'text-tomato' : ''}`}>
                {stage.count}
              </div>
              <div className="font-sans text-xs font-semibold text-fg2">{stage.label}</div>
            </div>
          ))}
        </div>
      </Tile>

      {/* 最近入库：海报行 */}
      <Tile className="lg:col-span-5 lg:row-start-2">
        <Kicker dot="fg3">最近入库</Kicker>
        <div className="mt-3 flex min-h-0 flex-1 gap-2">
          {(latest.length > 0 ? latest : [{ id: 0, name: '暂无入库' }]).map((v) => (
            <div key={v.id} className="relative min-w-0 flex-1 overflow-hidden rounded-poster bg-tile2">
              {v.poster ? (
                <img src={v.poster} alt="" className="h-full w-full object-cover" />
              ) : null}
              <span className="absolute inset-x-2 bottom-1 z-10 truncate text-xs font-semibold text-white">
                {v.name}
              </span>
              <div className="absolute inset-0 bg-gradient-to-b from-transparent to-black/70" />
            </div>
          ))}
        </div>
      </Tile>

      {/* 待处理 */}
      <Tile className="lg:col-span-3 lg:row-start-2">
        <Kicker dot="tomato">待处理 {pending + queue.dead}</Kicker>
        <div className="mt-2 flex min-h-0 flex-1 flex-col justify-between">
          {[
            { text: '待审评论/留言', count: pending, meta: '审核' },
            { text: '采集死信', count: queue.dead, meta: '采集' },
            { text: '排队中的采集', count: queue.queued, meta: '队列' },
          ].map((todo) => (
            <div key={todo.meta} className="flex items-center gap-2">
              <span className={`h-1 w-1 shrink-0 rounded-pill ${todo.count > 0 ? 'bg-tomato' : 'bg-fg3'}`} />
              <span className="min-w-0 truncate text-sm text-fg2">{todo.text}</span>
              <span className="ml-auto shrink-0 font-mono text-xs font-bold text-fg3">
                {todo.count} · {todo.meta}
              </span>
            </div>
          ))}
        </div>
      </Tile>
    </div>
  );
}
