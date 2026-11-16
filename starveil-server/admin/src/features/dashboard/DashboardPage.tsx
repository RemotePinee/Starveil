import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { BigNumber, Kicker, Tile } from '@/components/bento/Tile';
import { InboundBars } from '@/components/charts/InboundBars';
import { GlobeRegions, type RegionSlice } from '@/components/charts/GlobeRegions';
import { RevenueChart } from '@/components/charts/RevenueChart';
import { CollectPipeline } from './CollectPipeline';
import type { CollectJob, QueueStatus } from './dashboard-types';
import { IconFilm, IconReceipt, IconWallet } from '@/components/icons';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

// 水印：AI 生成的线稿，800×800 WebP（47KB，保留透明通道）。
// 原图 1254×1254 / 250KB，缩到 800 已够 2 倍屏（卡片里最大显示约 320px）。
import heroWatermark from '@/assets/hero-watermark.webp';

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

/** 近 14 天入库趋势，来自 /overview/trend；hero 卡底部那排小方块用它。 */
type TrendPoint = { day: string; vods: number; episodes: number };

/**
 * 最近入库：只读 vods/list 真实返回的字段。
 *
 * 原来这里声明了 `poster`，但 AdminVodRow 根本没这一列，
 * 于是十个格子永远是空占位 + 一行片名——像图挂了。改成片名/分类/时间。
 */
type LatestVod = { id: number; name: string; category?: string; updated_at?: string };

/** 每日已支付订单数，来自 /overview/orders-trend（真实数据，不用假曲线）。 */
type OrderTrendPoint = { day: string; orders: number; amount: number };

type DashboardData = {
  stats: Overview;
  latest: LatestVod[];
  queue: QueueStatus;
  jobs: CollectJob[];
  trend: TrendPoint[];
  orderTrend: OrderTrendPoint[];
  /** 用户地区分布（宽屏地球用）；后端没上线时是空数组。 */
  regions: RegionSlice[];
  regionTotal: number;
};

/** 宽屏阈值：与 styles/global.css 的 --breakpoint-wide（1100px）必须是同一个数。 */
const WIDE_QUERY = '(min-width: 1100px)';

/** 三个关键指标的取值，两种形态共用一份，改一处就够。 */
type StatData = {
  vodTotal: number;
  episodes: number;
  pending: number;
  amountToday: number;
  orderToday: number;
};

type StatRow = {
  label: string;
  value: string;
  unit?: string;
  note: string;
  /** 数字转警示色：待审核大于 0 时强调 */
  danger: boolean;
  /** 窄屏卡片右下角的水印图标 */
  icon: ReactNode;
};

/**
 * 三个关键指标：窄屏是三块带底色的横排卡片，宽屏是地球底下那排紧凑读数。
 *
 * 两种形态由调用方用 JS 媒体查询二选一，**不在同一个元素上写 hidden + wide:**。
 * Tailwind 4 把自定义断点（--breakpoint-wide）生成的 @media 整组排在基础工具类
 * 之前，同特异性下靠后的 hidden 永远胜出，元素会一直 display:none。
 */
function StatCells({ data, compact }: { data: StatData; compact: boolean }) {
  const rows: StatRow[] = [
    {
      label: '在架影片',
      value: String(data.vodTotal),
      unit: '部',
      note: `${data.episodes} 集`,
      danger: false,
      icon: <IconFilm className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-fg3 opacity-10" />,
    },
    {
      label: '待审核',
      value: String(data.pending),
      unit: '条',
      note: '评论与留言',
      danger: data.pending > 0,
      icon: <IconReceipt className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-tomato opacity-10" />,
    },
    {
      label: '今日收入',
      value: `¥${data.amountToday.toFixed(2)}`,
      note: `${data.orderToday} 笔已支付`,
      danger: false,
      icon: <IconWallet className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-lime opacity-15" />,
    },
  ];

  if (compact) {
    return (
      <div className="mt-2 grid shrink-0 grid-cols-3 gap-3 border-t border-line/60 pt-2">
        {rows.map((row) => (
          <div key={row.label}>
            <div className="font-mono text-kicker tracking-widest text-fg3">{row.label}</div>
            <div className="mt-1 flex items-baseline gap-1">
              <span
                className={`font-sans text-lg font-bold leading-none tabular ${row.danger ? 'text-tomato' : ''}`}
              >
                {row.value}
              </span>
              {row.unit ? <span className="font-mono text-kicker text-fg3">{row.unit}</span> : null}
            </div>
            <div className="mt-0.5 font-mono text-kicker text-fg3/70">{row.note}</div>
          </div>
        ))}
      </div>
    );
  }

  return (
    <div className="grid min-h-0 flex-1 grid-cols-3 gap-[var(--sf-space-2)]">
      {rows.map((row) => (
        <div
          key={row.label}
          className="relative flex flex-1 flex-col justify-center gap-1 overflow-hidden rounded-control bg-tile2 px-3 py-2"
        >
          {row.icon}
          <Kicker dot={row.danger ? 'tomato' : undefined}>{row.label}</Kicker>
          <BigNumber value={row.value} unit={row.unit} size="sm" tone={row.danger ? 'danger' : 'plain'} />
          <div className="font-mono text-xs font-semibold text-fg3">{row.note}</div>
        </div>
      ))}
    </div>
  );
}


/**
 * 运营总览 —— 与昨晚拍板的 Bento v3 稿一一对应。
 *
 * 上带：主格（今日可上架，青柠底）/ 播放趋势（面积图）/ 三段堆叠指标
 * 下带：采集流水线 / 最近入库 / 待处理清单
 *
 * 布局全部写成 Tailwind 工具类（原来在 global.css 里有一套 .bento/.tile-*）：
 * 断点 bento=1100 与平板 768 都是语义词，尺寸与原 CSS 逐值对齐。
 */
export function DashboardPage() {
  const [authed, setAuthed] = useState(true);
  /*
   * 宽/窄由 JS 媒体查询判断，不用 hidden + wide:flex 那套 CSS 断点切换。
   * Tailwind 4 把自定义断点（--breakpoint-wide）生成的 @media 整组排在基础工具类
   * 之前，同一元素上 hidden 与 wide:flex 冲突时永远是 hidden 胜出，容器会一直
   * display:none —— 地球因此量到 0×0、cobe 从不初始化。这个坑已经踩过三次
   * （md: 压过 wide:、tablet: 压过 wide:、hidden 压过 wide:flex）。
   */
  const [wide, setWide] = useState(() => window.matchMedia(WIDE_QUERY).matches);
  useEffect(() => {
    const mq = window.matchMedia(WIDE_QUERY);
    const onChange = () => setWide(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);
  /*
   * 五个接口一次取完：react-query 负责缓存与重试，
   * 401 走 AuthError → 统一登出（原来 catch 里把 401 也吞成 undefined，
   * 页面只会显示一堆 0，看起来像"数据没采上来"）。
   */
  /*
   * 五个接口一次取完。refetchInterval 跟着采集状态走：有排队或在跑时 3 秒一轮
   * （运营要看到"正在进行"真的在动），空闲 20 秒一轮；离开页面后 react-query
   * 自动停止轮询，不会在后台空打接口。
   */
  const query = useQuery({
    queryKey: ['dashboard'],
    queryFn: fetchDashboard,
    refetchInterval: (q) => {
      const data = q.state.data;
      const busy =
        (data?.queue.queued ?? 0) > 0 || (data?.jobs ?? []).some((j) => j.status === 'running');
      return busy ? 3_000 : 20_000;
    },
  });

  useEffect(() => {
    if (query.error instanceof AuthError) setAuthed(false);
  }, [query.error]);

  useAuthGuard(authed);

  const stats = query.data?.stats;
  const latest = query.data?.latest ?? [];
  const queue = query.data?.queue ?? { enabled: false, queued: 0, dead: 0 };
  const jobs = query.data?.jobs ?? [];
  const orderTrend = query.data?.orderTrend ?? [];
  const trend = query.data?.trend ?? [];
  // 近 14 天入库合计，给主格底部那行做对照（单看今日 5 部不知道体量大小）
  const trendTotal = trend.reduce((sum, point) => sum + point.vods, 0);
  const regions = query.data?.regions ?? [];
  const regionTotal = query.data?.regionTotal ?? 0;

  /*
   * hero 卡底部那排小方块是「近 14 天每日入库部数」：接口没回来时也要画满 14 根，
   * 否则数据到达时条数从 1 变 14，看起来像布局跳变；高度留 6% 下限，
   * 0 入库的那天不会缩成一条缝。
   *
   * 按「部数」而不是「集数」：集数是成批写进来的（一次采集给一部片写几十集），
   * 用它做峰值会让最后一根柱子冲到天花板，看不出入库节奏。
   * 所有柱子同色——原来最后两根用 tomato 只是"最近两天"的强调，没有图例，
   * 所有柱子同色——原来最后两根用 tomato 只是"最近两天"的强调，没有图例，
   * 很容易被读成"待处理"或"异常"；"待处理"已经由底部那行红字单独表达。
   */
  const inboundPoints =
    trend.length > 0
      ? trend.map((t) => ({ label: t.day, value: t.vods }))
      : [{ label: '—', value: 0 }];
  const vodToday = stats?.vod_today ?? 0;
  const pending = stats?.pending_review ?? 0;
  const episodes = stats?.episode_total ?? 0;
  const orderToday = stats?.order_today ?? 0;
  const vodTotal = stats?.vod_total ?? 0;
  const weekOrders = orderTrend.reduce((sum, p) => sum + p.orders, 0);
  const weekAmount = orderTrend.reduce((sum, p) => sum + p.amount, 0);

  const statData: StatData = {
    vodTotal,
    episodes,
    pending,
    amountToday: stats?.amount_today ?? 0,
    orderToday,
  };

  // 总览是整页数据源：拿不到就明确说"加载失败"，不要显示一屏 0 假装正常
  if (query.isError && !(query.error instanceof AuthError)) {
    return (
      <div className="grid flex-1 place-items-center">
        <div className="flex flex-col items-center gap-2">
          <p className="text-sm font-semibold text-tomato">{errorText(query.error, '总览加载失败，请重试')}</p>
          <button type="button" className="btn btn-ghost" onClick={() => void query.refetch()}>
            重试
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="grid min-h-0 flex-1 auto-rows-auto grid-cols-1 gap-[var(--sf-space-3)] overflow-y-auto tablet:max-wide:grid-cols-6 wide:auto-rows-[minmax(0,auto)] wide:grid-cols-12 wide:grid-rows-[minmax(0,1.32fr)_minmax(0,1fr)] wide:overflow-hidden">
      {/* 主格：青柠底，大数字 + 近 14 天入库分布 */}
      <Tile tone="lime" className="relative col-span-full tablet:max-wide:col-span-6 wide:col-span-4">
        {/*
          底纹（光晕 + 点阵）走 .hero-texture 这个类，定义在 controls.css：
          写在 JSX 内联 style 里会被 check-tokens 当成硬编码像素拦下。
          pointer-events-none + aria-hidden：纯装饰，不拦点击、不进读屏。
        */}
        <div aria-hidden className="hero-texture pointer-events-none absolute inset-0" />
        {/*
          水印偏右：左侧要留给大数字，右侧那片是空的。尺寸 24rem（h-96），
          柱子在后渲染会盖住下半部分，可见的是上半——那正是最空的一块。
          透明度 10%，压在底纹之上、内容之下；alt="" + aria-hidden 纯装饰。
        */}
        <img
          src={heroWatermark}
          alt=""
          aria-hidden
          className="pointer-events-none absolute -right-6 top-1/3 h-96 w-auto -translate-y-1/2 opacity-10 select-none"
        />
        <div className="relative flex min-h-0 flex-1 flex-col">
          <div className="flex items-baseline justify-between gap-2">
            <Kicker>今日入库</Kicker>
            {/* 右上角原本是"近 14 天每日"，那只是柱子的图例；换成累计值更有信息量 */}
            <span className="font-mono text-mini font-bold tracking-wide text-ink/70">
              {/* 主格是青柠底，用 ink 的 70% 透明度保持同一族的深色，不用 fg 系 */}
              近 14 天共 {trendTotal} 部
            </span>
          </div>

          <div className="mt-4 flex items-baseline">
            <span className="font-sans text-6xl font-bold leading-none tracking-tighter tabular">
              {vodToday}
            </span>
          </div>

          {/* 单列（<768）不放柱子：卡片只有 664px 宽却要摆 14 根，会被压成细线。 */}
          <div className="mt-4 h-(--sf-chart-h) min-h-0 flex-1 wide:h-auto max-tablet:hidden">
            <InboundBars points={inboundPoints} />
          </div>
        </div>
      </Tile>

      {/* 收入趋势：金额是主语，笔数退到副标题。 */}
      <Tile className="col-span-full tablet:max-wide:col-span-3 wide:col-span-5">
        <div className="flex items-baseline gap-2">
          <Kicker dot="lime">近 7 天收入</Kicker>
          <span className="ml-auto font-mono text-mini font-bold tracking-wide text-fg2">
            {weekOrders} 笔已支付
          </span>
        </div>

        <div className="mt-3 flex items-baseline gap-2">
          <span className="font-sans text-4xl font-bold leading-none tracking-tighter tabular">
            ¥{weekAmount.toFixed(2)}
          </span>
          <em className="font-sans text-xs font-bold not-italic text-fg3">近 7 天累计</em>
          <span className="ml-auto font-mono text-xs font-semibold text-fg3">
            今日 ¥{(stats?.amount_today ?? 0).toFixed(2)}
          </span>
        </div>

        {weekAmount > 0 ? (
          <div className="mt-3 flex min-h-0 flex-1 flex-col max-tablet:hidden">
            <RevenueChart
              points={orderTrend.map((p) => ({ label: p.day, value: p.amount }))}
              seriesLabel="收入"
            />
          </div>
        ) : (
          <div className="mt-3 flex min-h-0 flex-1 flex-col items-center justify-center gap-1 max-tablet:items-start max-tablet:justify-start max-tablet:pt-1">
            <span className="font-sans text-sm font-semibold text-fg2">近 7 天没有已支付订单</span>
            <span className="font-mono text-kicker tracking-widest text-fg3">订单支付成功后这里会出现收入曲线</span>
          </div>
        )}
      </Tile>

      {/*
        用户地区分布。宽屏只放地球（下面不再叠三个读数——用户要求去掉）；
        窄屏（<1100）这一列只有 200 多像素宽，地球会缩成一个斑点，所以只显示三块卡片。
        选哪套由上面的 wide 决定，不用 CSS 断点隐藏——理由见 wide 的注释。
      */}
      <Tile className="col-span-full tablet:max-wide:col-span-3 wide:col-span-3">
        {wide ? <GlobeRegions items={regions} total={regionTotal} /> : <StatCells data={statData} compact={false} />}
      </Tile>

      {/*
        采集流水线：排队 / 运行 / 死信三段状态 + 最近几条任务。
        这张卡原来放「近 14 天入库」的柱状图与四个环节计数——「待审评论」
        与右侧「待审核」卡重复，柱状图在 4/12 的窄列里也读不出东西。
        改成采集之后它回答的是"现在有没有在采、堵在哪一段"，
        实时刷新由上面 refetchInterval 驱动（有任务 3 秒，空闲 20 秒）。
      */}
      <Tile className="col-span-full tablet:max-wide:col-span-3 wide:col-span-4">
        <CollectPipeline queue={queue} jobs={jobs} />
      </Tile>

      {/* 最近入库：片名 / 分类 / 时间（后端不返回封面，不再画空海报位） */}
      <Tile className="col-span-full tablet:max-wide:col-span-3 wide:col-span-8">
        <div className="flex items-baseline gap-2">
          <Kicker dot="fg3">最近入库</Kicker>
          <span className="ml-auto font-mono text-mini font-bold tracking-wide text-fg2">{latest.length} 条</span>
        </div>
        {/* 宽屏只保留一排 5 张：第 6 个起隐藏。窄屏（<1100）两排各 5 张全部显示。
            grid-rows 只定义第一行高度，不隐藏的话多出来的 5 个会自动换到第二行。 */}
        <div className="mt-3 grid min-h-0 flex-1 auto-rows-auto grid-cols-5 gap-[var(--sf-space-2)] [&>*]:aspect-[2/3] wide:grid-rows-[minmax(0,1fr)] wide:[&>*]:aspect-auto wide:[&>*:nth-child(n+6)]:hidden">
          {/*
            固定 10 个槽位（2 排 × 5）：不足 10 条时用占位补齐，
            这样宽屏一排 5 张、窄屏两排 10 张都不会出现空槽。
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
            <div
              key={v.id}
              className="flex min-w-0 flex-col justify-between gap-1 overflow-hidden rounded-poster bg-tile2 px-2 py-1.5"
            >
              <span className="line-clamp-3 min-w-0 text-xs font-semibold text-fg" title={v.name}>
                {v.name}
              </span>
              <span className="truncate font-mono text-kicker text-fg3">{v.category || '—'}</span>
              <span className="truncate font-mono text-kicker text-fg3">{v.updated_at ?? ''}</span>
            </div>
          ))}
        </div>
      </Tile>
    </div>
  );
}

/**
 * fetchDashboard 并发取回总览需要的接口。
 *
 * 除地区分布外任何一个失败都让整页进入错误态；地区分布走 fetchRegions 单独兜底。
 */
async function fetchDashboard(): Promise<DashboardData> {
  const [stats, latest, queue, jobs, trend, orderTrend, regions] = await Promise.all([
    api.get<Overview>('overview'),
    api.get<{ list: LatestVod[] }>('vods/list?limit=10'),
    api.get<QueueStatus>('collect/status'),
    api.get<{ list: CollectJob[] }>('collect/jobs?limit=8'),
    api.get<{ list: TrendPoint[] }>('overview/trend?days=14'),
    api.get<{ list: OrderTrendPoint[] }>('overview/orders-trend?days=7'),
    fetchRegions(),
  ]);
  return {
    stats,
    latest: latest.list ?? [],
    queue,
    jobs: jobs.list ?? [],
    trend: trend.list ?? [],
    orderTrend: orderTrend.list ?? [],
    regions: regions.list ?? [],
    regionTotal: regions.total ?? 0,
  };
}

/**
 * 用户地区分布的数据源。
 *
 * 这个接口可能因为后端还没上线返回 404：单独 catch 成空数据，
 * 地球退化成空态即可，不能把整个总览拖进错误页。
 * 401 例外——那是会话问题，跟地区数据无关，照旧抛给页面统一登出。
 */
async function fetchRegions(): Promise<{ list: RegionSlice[]; total: number }> {
  try {
    return await api.get<{ list: RegionSlice[]; total: number }>('overview/regions');
  } catch (error) {
    if (error instanceof AuthError) throw error;
    return { list: [], total: 0 };
  }
}


