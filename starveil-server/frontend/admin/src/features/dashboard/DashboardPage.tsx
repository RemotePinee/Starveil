import { useEffect, useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { PageSkeleton } from '@/components/ui/PageSkeleton';
import { Kicker, Tile } from '@/components/bento/Tile';
import { InboundBars } from '@/components/charts/InboundBars';
import { GlobeRegions, type RegionSlice } from '@/components/charts/GlobeRegions';
import { RevenueChart } from '@/components/charts/RevenueChart';
import { CollectPipeline } from './CollectPipeline';
import type { CollectJob, QueueStatus } from './dashboard-types';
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
 * 最近入库：海报墙。
 *
 * 后端 AdminVodRow 之前没有 poster 列，只能退化成文字格；现在补上了，
 * 片名压在海报上、不再单独占一行，分类也不显示——概览页要看的是"进了哪些片"，
 * 分类在片库页有整列可以看。
 */
type LatestVod = { id: number; name: string; poster?: string; category?: string; created_at?: string; updated_at?: string };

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

import { StatCells, type StatData } from './stat-cells';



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
   * 宽/窄由 JS 媒体查询判断，不用 hidden + xl:flex 那套 CSS 断点切换。
   * Tailwind 4 把自定义断点（--breakpoint-wide）生成的 @media 整组排在基础工具类
   * 之前，同一元素上 hidden 与 xl:flex 冲突时永远是 hidden 胜出，容器会一直
   * display:none —— 地球因此量到 0×0、cobe 从不初始化。这个坑已经踩过三次
   * （md: 压过 xl:、tablet: 压过 xl:、hidden 压过 xl:flex）。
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
    placeholderData: keepPreviousData,
    refetchInterval: (q) => {
      const data = q.state.data;
      const busy = (data?.queue.queued ?? 0) > 0 || Boolean(data?.queue.current);
      return busy ? 3_000 : 20_000;
    },
    // 轮询刷新不驱动顶部进度条：那是后台自动取数，不是用户点了什么
    meta: { silent: true },
  });

  useEffect(() => {
    if (query.error instanceof AuthError) setAuthed(false);
  }, [query.error]);

  useAuthGuard(authed);

  const stats = query.data?.stats;
  const latest = query.data?.latest ?? [];
  /*
   * 只取前 10 条，显示几张交给 CSS 网格决定（见下方 grid-rows / overflow）：
   *   <768    grid-cols-7 grid-rows-1  → 一行 7 张，第 8-10 个溢出裁掉
   *   768-1279 grid-cols-5 grid-rows-2 → 两行 10 张
   *   ≥1280   grid-cols-5 grid-rows-1  → 一行 5 张
   *
   * 用 CSS 而不是 JS 判断：matchMedia 的结果和 Tailwind 的 xl: 曾出现对不上，
   * 窗口已经并排了、张数却还按双列算。布局由网格自己决定，两边就不会打架。
   */
  const shown = latest.slice(0, 10);
  const queue = query.data?.queue ?? { enabled: false, queued: 0, dead: 0 };
  const jobs = query.data?.jobs ?? [];
  const orderTrend = query.data?.orderTrend ?? [];
  const trend = query.data?.trend ?? [];
  // 近 14 天入库合计，给主格底部那行做对照（单看今日 5 部不知道体量大小）
  const trendTotal = trend.reduce((sum, point) => sum + point.vods, 0);
  const regions = query.data?.regions ?? [];
  const regionTotal = query.data?.regionTotal ?? 0;


  /*
   * 近 14 天每日入库部数。按「部数」而不是「集数」：集数是成批写进来的，
   * 用它做峰值会让最高那根冲到天花板，看不出入库节奏。
   */
  const inboundPoints =
    trend.length > 0
      ? trend.map((t) => ({ label: t.day, value: t.vods }))
      : [{ label: "—", value: 0 }];
  const vodToday = stats?.vod_today ?? 0;
  const pending = stats?.pending_review ?? 0;
  // 图表只画最近 7 天，所以"有没有数据"也按这 7 天算：前 7 天有、后 7 天全零时，
  // 图表仍是一条贴底的平线，不能只看 14 天合计。
  const inboundWeekTotal = inboundPoints.slice(-7).reduce((sum, point) => sum + point.value, 0);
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

  /*
   * 首次加载：铺一层与真实布局同形的骨架。
   *
   * 之前没有这个分支，query.data 是 undefined，各卡片按空数组/0 渲染，
   * 于是刷新时整屏先闪一下「暂无入库 / ¥0.00 / 还没有地区数据」，
   * 数据回来再跳成真实值——看起来像数据丢了。
   *
   * 骨架用与真实栅格相同的列跨度，数据到达时布局不位移，只换内容。
   */
  if (query.isPending) {
    return <PageSkeleton />;
  }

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
    <div className="grid min-h-0 flex-1 auto-rows-auto grid-cols-1 gap-[var(--sf-space-3)] overflow-y-auto md:grid-cols-6 xl:auto-rows-[minmax(0,auto)] xl:grid-cols-12 xl:grid-rows-[minmax(0,1.32fr)_minmax(0,1fr)] xl:overflow-hidden">
      {/* 主格：青柠底，大数字 + 近 14 天入库分布 */}
      <Tile tone="lime" className="relative col-span-full md:col-span-6 xl:col-span-4">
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

          {/*
           * 底部是近 14 天的每日入库柱状。
           * 数据量与今天同量级时柱子比例正常；只把这一天特别高的显示出来，
           * 精确值靠 tooltip。
           */}
          {/*
           * 出血容器：-mx-4 抵消卡片的 px-4，图表因此拿到卡片全宽；
           * 曲线与渐变靠图表内部的负 margin 再压出内边距，点与悬停竖线仍留在内容区。
           * 只做横向出血（贴卡片左右边），**不贴卡片底边**：曲线与卡片下沿之间留出
           * 卡片自身的 py-3，零基线不会贴着卡片边缘。
           */}
          {inboundWeekTotal === 0 ? (
            // 没有入库数据时 recharts 会画一条贯穿卡片的零基线，很难看；换成卡片内垂直居中的说明。
            // 有数据时仍走原来的图表分支，图表本身一行不动。
            <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center gap-1 text-center">
              <span className="font-sans text-sm font-semibold text-ink/70">近 7 天还没有入库</span>
              <span className="font-mono text-kicker tracking-widest text-ink/50">入库成功后这里会显示每日趋势</span>
            </div>
          ) : (
            <div className="-mx-4 mt-4 min-h-0 flex-1">
              <InboundBars points={inboundPoints} />
            </div>
          )}
        </div>
      </Tile>

      {/* 收入趋势：金额是主语，笔数退到副标题。 */}
      <Tile className="col-span-full md:col-span-3 xl:col-span-5">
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
          <div className="mt-3 flex min-h-0 flex-1 flex-col max-md:hidden">
            <RevenueChart
              points={orderTrend.map((p) => ({ label: p.day, value: p.amount }))}
              seriesLabel="收入"
            />
          </div>
        ) : (
          <div className="mt-3 flex min-h-0 flex-1 flex-col items-center justify-center gap-1 max-md:items-start max-md:justify-start max-md:pt-1">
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
      <Tile className="col-span-full md:col-span-3 xl:col-span-3">
        {wide ? <GlobeRegions items={regions} total={regionTotal} /> : <StatCells data={statData} compact={false} />}
      </Tile>

      {/*
        采集流水线：排队 / 运行 / 死信三段状态 + 最近几条任务。
        这张卡原来放「近 14 天入库」的柱状图与四个环节计数——「待审评论」
        与右侧「待审核」卡重复，柱状图在 4/12 的窄列里也读不出东西。
        改成采集之后它回答的是"现在有没有在采、堵在哪一段"，
        实时刷新由上面 refetchInterval 驱动（有任务 3 秒，空闲 20 秒）。
      */}
      <Tile className="col-span-full md:col-span-3 xl:col-span-4">
        <CollectPipeline queue={queue} jobs={jobs} />
      </Tile>

      {/* 最近入库：片名 / 分类 / 时间（后端不返回封面，不再画空海报位） */}
      <Tile className="col-span-full md:col-span-3 xl:col-span-8">
        <div className="flex items-baseline gap-2">
          <Kicker dot="fg3">最近入库</Kicker>
          {/*
           * 数字跟着实际渲染的格子走，不是后端返回的条数。
           * 后端固定取 10 条（宽屏 5 张 + 窄屏两排 10 张共用一份数据），
           * 直接把 latest.length 印上去，宽屏就会出现「10 条」配 5 张海报。
           */}
          {/* 三档各写一次，跟着网格的断点走，和画面永远一致 */}
          <span className="ml-auto font-mono text-mini font-bold tracking-wide text-fg2">
            <span className="md:hidden">{Math.min(7, shown.length)} 条</span>
            <span className="hidden md:inline xl:hidden">{Math.min(10, shown.length)} 条</span>
            <span className="hidden xl:inline">{Math.min(5, shown.length)} 条</span>
          </span>
        </div>
        {/*
         * 宽屏一排 5 张、窄屏两排 10 张。
         *
         * 格子不再写 aspect-[2/3]：窗口拉高时固定比例会把海报卡在原高度，
         * 下面空出一截。改成整格撑满，海报 object-cover 自己裁。
         */}
        <div
          className="mt-3 grid min-h-0 grid-cols-7 gap-[var(--sf-space-2)] md:flex-1 md:grid-cols-5 md:grid-rows-2 xl:grid-rows-1"
        >
          {shown.map((v, i) => (
            <div
              key={v.id}
              /*
               * 显示几张完全交给这三个类，不再靠 overflow 裁：
               *   索引 0-4  三档都显示（宽屏 5 张）
               *   索引 5-6  双列与单列显示，宽屏隐藏（单列 7 张）
               *   索引 7-9  仅双列显示（双列 10 张）
               * overflow-hidden 会把第 8 张之后的整行裁掉，
               * 而 aspect 撑高后容器不够高，看起来就像"只剩三个"。
               */
              className={`relative min-w-0 overflow-hidden rounded-poster bg-tile2 ${
                i >= 7 ? 'hidden md:block' : ''
              } ${i >= 5 ? 'xl:hidden' : ''} max-md:aspect-[2/3] md:h-full`}
              title={`${v.name}${v.created_at || v.updated_at ? ` · ${v.created_at || v.updated_at}` : ''}`}
            >
              {v.poster ? (
                <img
                  src={v.poster}
                  alt=""
                  loading="lazy"
                  className="absolute inset-0 h-full w-full object-cover"
                />
              ) : null}
              {/*
                片名压在海报上，不另起一行：海报墙的信息重心是画面，
                单独一列文字会把 5 张挤成 5 个细条。
                顶部渐变保证浅色海报上也能读清。
              */}
              <div className="absolute inset-x-0 top-0 bg-gradient-to-b from-scrim to-transparent px-1.5 pb-4 pt-1.5">
                <span className="line-clamp-2 text-mini font-semibold leading-tight text-onimage">
                  {v.name}
                </span>
              </div>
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
 *
 * 全部静默：这一页本来就每 3/20 秒自动刷新，让这些请求驱动顶部进度条
 * 只会看到条自己闪。用户真正操作的请求（保存、删除、入队）照常让条动。
 */
async function fetchDashboard(): Promise<DashboardData> {
  const opts = { silent: true };
  const [stats, latest, queue, jobs, trend, orderTrend, regions] = await Promise.all([
    api.get<Overview>('overview', undefined, opts),
    api.get<{ list: LatestVod[] }>('vods/list?limit=10&sort=created&no_total=1', undefined, opts),
    api.get<QueueStatus>('collect/status', undefined, opts),
    api.get<{ list: CollectJob[] }>('collect/jobs?limit=8', undefined, opts),
    api.get<{ list: TrendPoint[] }>('overview/trend?days=14', undefined, opts),
    api.get<{ list: OrderTrendPoint[] }>('overview/orders-trend?days=7', undefined, opts),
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
    // 跟随 fetchDashboard 轮询触发，必须走 silent，避免每次后台刷新触发顶部进度条
    return await api.get<{ list: RegionSlice[]; total: number }>('overview/regions', undefined, { silent: true });
  } catch (error) {
    if (error instanceof AuthError) throw error;
    return { list: [], total: 0 };
  }
}


