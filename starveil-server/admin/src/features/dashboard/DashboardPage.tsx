import { useEffect, useState } from 'react';
import { BigNumber, Kicker, Tile } from '@/components/bento/Tile';
import { IconFilm, IconReceipt, IconWallet } from '@/components/icons';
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

/** 每日已支付订单数，来自 /overview/orders-trend（真实数据，不用假曲线）。 */
type OrderTrendPoint = { day: string; orders: number; amount: number };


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
  const [orderTrend, setOrderTrend] = useState<OrderTrendPoint[]>([]);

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
      .get<{ list: LatestVod[] }>('vods/list?limit=10')
      .then((res) => setLatest(res.list ?? []))
      .catch(() => undefined);
    void api
      .get<QueueStatus>('collect/status')
      .then(setQueue)
      .catch(() => undefined);
    void api
      .get<{ list: OrderTrendPoint[] }>('overview/orders-trend?days=7')
      .then((res) => setOrderTrend(res.list ?? []))
      .catch(() => undefined);
  }, []);

  const peak = Math.max(1, ...trend.map((t) => t.episodes));
  /*
   * 首帧也要画满 14 根柱子：之前接口没回来时只渲染 1 根、
   * 数据到了再变成 14 根，看起来像布局跳变。
   */
  const bars = (
    trend.length > 0 ? trend : Array.from({ length: 14 }, () => ({ day: '—', vods: 0, episodes: 0 }))
  ).map((t, i, all) => ({
    day: t.day,
    episodes: t.episodes,
    h: Math.max(6, Math.round((t.episodes / peak) * 92)),
    kind: i >= all.length - 2 ? 'm' : 'f',
  }));

  /*
   * 横轴日期也要"首帧就有"：接口没回来时用本地日期算出最近 14 天的三个刻度，
   * 数据回来后再换成接口返回的真实日期。否则刷新后先是空标签、再冒出日期，
   * 底部那行字会往上一顶。
   */
  const dayLabel = (offset: number): string => {
    const d = new Date();
    d.setDate(d.getDate() - offset);
    return `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  };
  const axisDays =
    trend.length > 0
      ? [trend[0]?.day ?? '', trend[Math.floor(trend.length / 2)]?.day ?? '', trend[trend.length - 1]?.day ?? '']
      : [dayLabel(13), dayLabel(6), dayLabel(0)];

  /*
   * 面积图用真实订单数画折线：x 按序号均分，y 按最大值归一。
   * 全是 0 时给一条 0 基线，不做"假上扬"。
   */
  const orderPeak = Math.max(1, ...orderTrend.map((p) => p.orders));
  const chartPts = (orderTrend.length > 0 ? orderTrend : [{ day: '—', orders: 0, amount: 0 }]).map(
    (p, i, all) => ({
      x: all.length === 1 ? 0 : Math.round((i / (all.length - 1)) * 320),
      y: Math.round(112 - (p.orders / orderPeak) * 96),
      orders: p.orders,
      day: p.day,
    }),
  );
  const linePath = chartPts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x},${p.y}`).join(' ');
  const areaPath = `${linePath} L320,120 L0,120Z`;

  const vodToday = stats?.vod_today ?? 0;
  const pending = stats?.pending_review ?? 0;
  const episodes = stats?.episode_total ?? 0;
  const orderToday = stats?.order_today ?? 0;
  const vodTotal = stats?.vod_total ?? 0;

  /*
   * 首帧骨架：五个接口没齐之前，只露卡片盒子、不露内容。
   * bento 的行高由 grid 决定、与内容无关，所以隐藏内容不会造成任何重排——
   * 数据一到整体淡入，避免"先空态、再图表"的两套排版先后出现。
   */

  return (
    <div className="bento">
      {/* 主格：青柠底，大数字 + 柱状分布 */}
      <Tile tone="lime" className="tile-hero">
        <Kicker>今天能上架</Kicker>
        <div className="mt-4 flex items-baseline">
          <span className="font-sans text-6xl font-bold leading-none tracking-tighter tabular">{vodToday}</span>
          <em className="ml-1 font-sans text-xs font-bold not-italic opacity-50">部</em>
        </div>

        <div className="hero-chart mt-4 flex min-h-0 flex-1 items-end gap-1">
          {bars.map((bar, i) => (
            <i
              key={i}
              title={`${bar.day}：${bar.episodes} 集`}
              className={`min-h-1 flex-1 rounded-sm anim-rise ${BAR_BG[bar.kind]}`}
              style={{ height: `${bar.h}%`, animationDelay: `${i * 24}ms` }}
            />
          ))}
        </div>

        <div className="mt-3 flex items-baseline gap-2 font-mono text-xs font-semibold tracking-wide text-ink/55">
          <b className="font-bold text-tomato">{pending} 条待处理</b>
          <span>· 今日入库 {vodToday} 部</span>
        </div>
      </Tile>

      {/* 播放趋势：面积图 + 横轴；没有已支付订单时不画网格与坐标轴，改为空态 */}
      <Tile className="tile-orders">
        {(() => {
          const weekOrders = orderTrend.reduce((sum, p) => sum + p.orders, 0);
          const weekAmount = orderTrend.reduce((sum, p) => sum + p.amount, 0);
          const hasData = weekOrders > 0;
          return (
            <>
              <div className="flex items-baseline gap-2">
                <Kicker dot="lime">近 7 天订单</Kicker>
                <span className="ml-auto font-mono text-kicker tracking-widest text-fg3">
                  ¥{weekAmount.toFixed(2)}
                </span>
              </div>

              <div className="mt-3 flex items-baseline gap-2">
                <span className="font-sans text-4xl font-bold leading-none tracking-tighter tabular">
                  {weekOrders}
                </span>
                <em className="font-sans text-xs font-bold not-italic text-fg3">笔已支付</em>
                <span className="ml-auto font-mono text-xs font-semibold text-fg3">
                  今日 {orderToday} 笔
                </span>
              </div>

              {hasData ? (
                <div className="mt-3 flex min-h-0 flex-1 flex-col">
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
                    <path d={areaPath} fill="url(#playGrad)" className="anim-fade-up" />
                    <path
                      d={linePath}
                      fill="none"
                      stroke="var(--sf-lime)"
                      strokeWidth="2"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      pathLength={1}
                      className="anim-draw"
                    />
                  </svg>
                  <div className="flex justify-between pt-2 font-mono text-kicker tracking-widest text-fg3">
                    {orderTrend.map((p, i) => (
                      <span key={`${p.day}-${i}`}>
                        {i === orderTrend.length - 1 ? 'TODAY' : p.day}
                      </span>
                    ))}
                  </div>
                </div>
              ) : (
                <div className="mt-3 flex min-h-0 flex-1 flex-col items-center justify-center gap-1">
                  <span className="font-sans text-sm font-semibold text-fg2">近 7 天没有已支付订单</span>
                  <span className="font-mono text-kicker tracking-widest text-fg3">
                    订单支付成功后这里会出现趋势线
                  </span>
                </div>
              )}
            </>
          );
        })()}
      </Tile>

      {/* 三段堆叠指标 */}
      <Tile className="tile-quick">
        {/*
          三块指标跟随"整体布局断点"变化（1100 / 768 与 bento 网格同一条线）：
          - ≥1100：竖向三行（宽屏原样）
          - <1100：横向三列
          中间的尺寸区间不再自己乱变，避免出现"宽屏也变窄排"的情况。
        */}
        <div className="quick-grid min-h-0 flex-1">
          <div className="relative flex flex-1 flex-col justify-center gap-1 overflow-hidden rounded-control bg-tile2 px-3 py-2">
            {/* 水印图标：压在右下角，不参与排版，只负责给色块一点层次 */}
            <IconFilm className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-fg3 opacity-10" />
            <Kicker>在架影片</Kicker>
            <BigNumber value={String(vodTotal)} unit="部" size="sm" />
            <div className="font-mono text-xs font-semibold text-fg3">{episodes} 集</div>
          </div>
          <div className="relative flex flex-1 flex-col justify-center gap-1 overflow-hidden rounded-control bg-tile2 px-3 py-2">
            <IconReceipt className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-tomato opacity-10" />
            <Kicker dot="tomato">待审核</Kicker>
            <BigNumber value={String(pending)} unit="条" size="sm" tone="danger" />
            <div className="font-mono text-xs font-semibold text-fg3">评论与留言待处理</div>
          </div>
          <div className="relative flex flex-1 flex-col justify-center gap-1 overflow-hidden rounded-control bg-tile2 px-3 py-2">
            <IconWallet className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-lime opacity-15" />
            <Kicker>今日收入</Kicker>
            <BigNumber value={`¥${(stats?.amount_today ?? 0).toFixed(2)}`} size="sm" />
            <div className="font-mono text-xs font-semibold text-fg3">{orderToday} 笔已支付订单</div>
          </div>
        </div>
      </Tile>

      {/*
        采集流水线：近 14 天入库量柱状图（真实数据，来自 /overview/trend：
        每日新增剧集数 = 柱高，新增影片数 = 顶部深色段），底部是四个环节计数。
        没有数据时柱高为 0，轨迹与坐标轴照样画出来，不做假曲线。
      */}
      <Tile className="tile-pipe">
        <div className="flex items-baseline gap-2">
          <Kicker dot="lime">近 14 天入库</Kicker>
          <span className="ml-auto flex items-center gap-3 font-mono text-kicker tracking-widest text-fg3">
            <span className="flex items-center gap-1">
              <i className="h-1.5 w-1.5 rounded-pill bg-lime" />剧集
            </span>
            <span className="flex items-center gap-1">
              <i className="h-1.5 w-1.5 rounded-pill bg-fg" />影片
            </span>
          </span>
        </div>

        {/*
          图表区域无条件渲染（含坐标轴与日期标签）：
          之前按"接口回来了没有 / 有没有数据"换成不同的块，块高度不同，
          数据一到整个 bento 就重排一次——这就是"刷新后卡片大小跳一下"。
          现在图先画出来（数据为 0 时是空轴），数据回来只是柱高变化。
        */}
        <div className="pipe-chart mt-2 flex min-h-0 flex-1 flex-col">
          <svg viewBox="0 0 280 100" preserveAspectRatio="none" className="min-h-0 w-full flex-1">
            <g stroke="var(--sf-line)" strokeWidth="0.5">
              <line x1="0" y1="0" x2="280" y2="0" />
              <line x1="0" y1="50" x2="280" y2="50" />
            </g>
            {(trend.length > 0 ? trend : Array.from({ length: 14 }, () => ({ day: '—', vods: 0, episodes: 0 }))).map(
              (t, i, all) => {
                const slot = 280 / all.length;
                const w = slot * 0.58;
                const x = i * slot + (slot - w) / 2;
                const epH = (t.episodes / peak) * 96;
                const vdH = (t.vods / peak) * 96;
                return (
                  <g key={`${t.day}-${i}`}>
                    <rect
                      x={x}
                      y={100 - epH}
                      width={w}
                      height={epH}
                      fill="var(--sf-lime)"
                      rx="1"
                      className="anim-rise"
                      style={{ animationDelay: `${i * 26}ms`, transformOrigin: `${x + w / 2}px 100px` }}
                    />
                    <rect
                      x={x}
                      y={100 - epH - vdH}
                      width={w}
                      height={vdH}
                      fill="var(--sf-fg)"
                      rx="1"
                      className="anim-rise"
                      style={{
                        animationDelay: `${i * 26 + 60}ms`,
                        transformOrigin: `${x + w / 2}px 100px`,
                      }}
                    />
                  </g>
                );
              },
            )}
            <line x1="0" y1="99.5" x2="280" y2="99.5" stroke="var(--sf-line)" strokeWidth="1" />
          </svg>
          <div className="flex justify-between pt-1.5 font-mono text-kicker tracking-widest text-fg3">
            <span>{axisDays[0]}</span>
            <span>{axisDays[1]}</span>
            <span>{axisDays[2]}</span>
          </div>
        </div>

        {/*
          只放「入库侧」的指标：待审/死信/排队三件套在右边环形图里已经有了，
          这里重复一遍既占地方又误导（看起来像两组不同的数）。
        */}
        {/* 不再画分割线：靠下方留白把指标区和图表分开，线在暗色/浅色下都显得生硬 */}
        {/* 四个运营指标：都是真实字段，横向等分贴底 */}
        <div className="mt-4 grid grid-cols-4 gap-2">
          {[
            { label: '待审评论', count: pending },
            { label: '采集死信', count: queue.dead ?? 0, danger: (queue.dead ?? 0) > 0 },
            { label: '排队中', count: queue.queued ?? 0 },
            { label: '上次入库', count: queue.last?.imported ?? 0 },
          ].map((s) => (
            <div key={s.label} className="flex flex-col items-center gap-0.5 text-center">
              <span
                className={`font-sans text-lg font-bold leading-none tabular ${
                  s.danger ? 'text-tomato' : ''
                }`}
              >
                {s.count}
              </span>
              <span className="text-xs font-semibold text-fg3">{s.label}</span>
            </div>
          ))}
        </div>
      </Tile>

      {/* 最近入库：海报行 */}
      <Tile className="tile-latest">
        <Kicker dot="fg3">最近入库</Kicker>
        <div className="latest-grid mt-3 min-h-0 flex-1">
          {/*
            固定 10 个槽位（2 排 × 5）：接口返回不足 10 条时用占位块补齐，
            这样宽屏一排 5 张、窄屏两排 10 张都不会出现空槽；
            返回多于 10 条也只取前 10 条，避免网格被撑出第三排。
          */}
          {(latest.length >= 10
            ? latest.slice(0, 10)
            : [
                ...latest,
                ...Array.from({ length: 10 - latest.length }, (_, i): LatestVod => ({
                  id: -1 - i,
                  name: '暂无入库',
                })),
              ]
          ).map((v) => (
            <div key={v.id} className="relative min-w-0 overflow-hidden rounded-poster bg-tile2">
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

    </div>
  );
}
