/**
 * 手机预览：按客户端首页真实结构渲染，卡片比例与信息层级照抄 feature/home。
 *
 * 从客户端源码取到的关键数值：
 * - 轮播：整宽 16:9，标题压在左下、圆点在右下，图上有一层自下而上的渐变；
 * - 编辑精选：横向滑动，卡片宽高比 0.72，**片名在图片下方**，不压在海报上；
 * - 热度榜：横向滑动，海报 0.66，左上角名次角标，片名 + 元信息都在海报下方；
 * - 专区：网格，`grid2` 两列、其它三列，海报 0.66 + 片名在下；
 * - 猜你喜欢：三列海报网格，片名在下；
 * - 快捷入口：每行 2 个 16:9 卡片，背景图 + 底部渐变 + 标题压在图上。
 */
import { TabIcon } from './TabIcon';

export type PreviewVod = { id: number; name: string; pic?: string };
export type PreviewBanner = { id: number; title: string; pic: string };
export type PreviewLink = { title: string; pic?: string };
export type PreviewBlock = { id: number; title: string; layout: string; vods: PreviewVod[] };
export type PreviewDock = { label: string; icon: string; visible: boolean };

export type PhonePreviewProps = {
  dockIcons: boolean;
  dockTabs: PreviewDock[];
  banners: PreviewBanner[];
  links: PreviewLink[];
  featured: PreviewGroup;
  blocks: PreviewBlock[];
  hot: PreviewGroup;
  guess: PreviewGroup;
  continueWatching: PreviewVod[];
  modules: string[];
};

/** 一个位置的标题 + 影片：标题来自后台配置（留空时用默认文案）。 */
export type PreviewGroup = { title: string; vods: PreviewVod[] };

const CATEGORIES = ['推荐', '短剧', '电影', '剧集', '动漫'];
const TONES = 5;

export const MODULE_LABELS: Record<string, string> = {
  banner: '轮播',
  featured: '编辑精选',
  links: '快捷入口',
  blocks: '专区',
  continue: '继续观看',
  topic: '专题',
  live: '直播',
  hot: '热度榜',
  guess: '猜你喜欢',
};

export function PhonePreview(props: PhonePreviewProps) {
  return (
    <div className="flex h-full items-center justify-center">
      {/*
       * 真机比例：322 × 19.5/9 ≈ 698。之前让手机撑满容器高度（约 950），
       * 看起来像被拉长的板子，和真机差得远，所以改成按宽度定高。
       * 外圈 tile 底色当机身，内层 canvas 当屏幕——不画边框也能分出层次。
       */}
      <div className="flex w-phone flex-col overflow-hidden rounded-phone bg-tile p-1.5 shadow-phone">
        <div className="flex aspect-[9/19.5] w-full flex-col overflow-hidden rounded-phone bg-canvas">
          <div className="no-scrollbar flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 pb-3 pt-2.5">
            <TopBar />
            {props.modules.map((m) => (
              <Section key={m} module={m} {...props} />
            ))}
          </div>
          <Dock icons={props.dockIcons} tabs={props.dockTabs} />
        </div>
      </div>
    </div>
  );
}

function TopBar() {
  return (
    <>
      <div className="flex shrink-0 items-center gap-1.5 px-0.5">
        <span className="grid h-4 w-4 place-items-center rounded-tiny bg-lime text-kicker font-extrabold text-ink">
          S
        </span>
        <div className="flex h-6 flex-1 items-center gap-1.5 rounded-pill bg-tile px-2 text-kicker text-fg3">
          <span aria-hidden>⌕</span>
          搜索你想看的
        </div>
        <span className="grid h-6 place-items-center rounded-pill bg-tile px-2 text-kicker font-semibold text-fg">
          筛选
        </span>
      </div>
      <div className="flex shrink-0 items-center gap-2.5 overflow-hidden px-0.5">
        {CATEGORIES.map((c, i) => (
          <span key={c} className={i === 0 ? 'text-micro font-bold text-fg' : 'text-kicker text-fg3'}>
            {c}
          </span>
        ))}
      </div>
    </>
  );
}

function Section({ module, ...props }: { module: string } & PhonePreviewProps) {
  switch (module) {
    case 'banner':
      return props.banners[0] ? <BannerHero banner={props.banners[0]} /> : null;
    case 'featured':
      return props.featured.vods.length > 0 ? (
        <ScrollRow title={props.featured.title} vods={props.featured.vods} card="editorial" />
      ) : null;
    case 'links':
      return props.links.length > 0 ? <LinkGrid links={props.links} /> : null;
    case 'blocks':
      return (
        <>
          {props.blocks.map((b) => (
            <PosterGrid
              key={b.id}
              title={b.title}
              vods={b.vods}
              columns={b.layout === 'grid2' ? 2 : 3}
            />
          ))}
        </>
      );
    case 'hot':
      return props.hot.vods.length > 0 ? (
        <ScrollRow title={props.hot.title} vods={props.hot.vods} card="rank" ranked />
      ) : null;
    case 'guess':
      return props.guess.vods.length > 0 ? (
        <PosterGrid title={props.guess.title} vods={props.guess.vods} columns={3} />
      ) : null;
    case 'continue':
      // 客户端按用户进度出内容，后台拿不到；没有数据时也画占位，否则看不出这个模块存在
      return <ContinueRow vods={props.continueWatching} />;
    case 'topic':
    case 'live':
      return (
        <ScrollRow
          title={MODULE_LABELS[module] ?? module}
          vods={props.hot.vods.slice(0, 3)}
          card="rank"
          hint={props.hot.vods.length === 0 ? '客户端按接口返回渲染' : undefined}
        />
      );
    default:
      return null;
  }
}

/** 16:9 整宽轮播：图 + 自下而上渐变，标题左下、圆点右下。 */
function BannerHero({ banner }: { banner: PreviewBanner }) {
  return (
    <div className="relative aspect-video w-full shrink-0 overflow-hidden rounded-card bg-tile2">
      <Cover src={banner.pic} id={banner.id} />
      <div className="absolute inset-0 bg-gradient-to-t from-ink/80 via-ink/15 to-transparent" />
      <b className="absolute inset-x-2 bottom-2 z-10 truncate text-micro font-bold text-onimage">
        {banner.title || '轮播'}
      </b>
      <div className="absolute inset-x-2 bottom-1 z-10 flex justify-end gap-1">
        {[0, 1, 2].map((i) => (
          <i key={i} className={`h-0.5 rounded-pill ${i === 0 ? 'w-2.5 bg-onimage' : 'w-1 bg-onimage/50'}`} />
        ))}
      </div>
    </div>
  );
}

/** 快捷入口：每行 2 个 16:9 卡片，背景图 + 底部渐变 + 标题压在图上。 */
function LinkGrid({ links }: { links: PreviewLink[] }) {
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      {/* 客户端 HomeLinksRow 没有区块标题，直接是一行两列卡片 */}
      <div className="grid grid-cols-2 gap-1.5">
        {links.slice(0, 4).map((l, i) => (
          <div
            key={`${l.title}-${i}`}
            className="relative aspect-video overflow-hidden rounded-card bg-tile2"
          >
            <Cover src={l.pic} id={i} />
            <div className="absolute inset-0 bg-gradient-to-t from-ink/75 via-ink/10 to-transparent" />
            <span className="absolute inset-x-1.5 bottom-1 z-10 truncate text-kicker font-semibold text-onimage">
              {l.title}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

/** 横向滑动行：编辑精选（0.72 卡片）/ 热度榜（0.66 海报 + 名次）。 */
function ScrollRow({
  title,
  vods,
  card,
  ranked,
  hint,
}: {
  title: string;
  vods: PreviewVod[];
  card: 'editorial' | 'rank';
  ranked?: boolean;
  hint?: string;
}) {
  const items = vods.length > 0 ? vods.slice(0, 4) : PLACEHOLDERS;
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={title} hint={hint} />
      <div className="flex gap-1.5 overflow-hidden">
        {items.map((v, i) => (
          <div key={`${v.id}-${i}`} className={card === 'editorial' ? 'w-editorialcard shrink-0' : 'w-rankcard shrink-0'}>
            <div
              className={`relative overflow-hidden rounded-card bg-tile2 ${
                card === 'editorial' ? 'aspect-[72/100]' : 'aspect-[66/100]'
              }`}
            >
              <Cover src={v.pic} id={v.id} />
              {ranked ? (
                <span className="absolute left-1 top-1 z-10 rounded-tiny bg-tomato px-1 text-kicker font-extrabold text-onimage">
                  {i + 1}
                </span>
              ) : null}
            </div>
            <div className="mt-1 truncate text-mini font-semibold tracking-tight text-fg">{v.name}</div>
            {ranked ? <div className="truncate font-mono text-kicker text-fg3">#{v.id}</div> : null}
          </div>
        ))}
      </div>
    </div>
  );
}

/** 海报网格：专区（2/3 列）与猜你喜欢（3 列），片名都在海报下方。 */
function PosterGrid({ title, vods, columns }: { title: string; vods: PreviewVod[]; columns: number }) {
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={title} />
      <div className={`grid gap-1.5 ${columns === 2 ? 'grid-cols-2' : 'grid-cols-3'}`}>
        {vods.slice(0, columns * 2).map((v, i) => (
          <div key={`${v.id}-${i}`}>
            <div className="relative aspect-[66/100] overflow-hidden rounded-card bg-tile2">
              <Cover src={v.pic} id={v.id} />
            </div>
            <div className="mt-1 truncate text-mini font-semibold tracking-tight text-fg">{v.name}</div>
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * 继续观看：横滑宽卡（客户端 CONTINUE_RATIO=1.6），海报底部一条进度，
 * 下面是片名和「看到第 N 集 · xx%」。后台拿不到真实进度，这里按示例进度画。
 */
function ContinueRow({ vods }: { vods: PreviewVod[] }) {
  const percent = 42;
  const items = vods.length > 0 ? vods.slice(0, 3) : PLACEHOLDERS.slice(0, 3);
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title="继续观看" hint={vods.length === 0 ? '客户端按用户进度显示' : undefined} />
      <div className="flex gap-1.5 overflow-hidden">
        {items.map((v, i) => (
          <div key={`${v.id}-${i}`} className="w-continuecard shrink-0">
            <div className="relative aspect-[16/10] overflow-hidden rounded-card bg-tile2">
              <Cover src={v.pic} id={v.id} />
              <div className="absolute inset-x-0 bottom-0 z-10 h-0.5 bg-onimage/20">
                <div className="h-full bg-lime" style={{ width: `${percent}%` }} />
              </div>
            </div>
            <div className="mt-1 truncate text-mini font-semibold tracking-tight text-fg">{v.name}</div>
            <div className="truncate font-mono text-kicker text-fg3">看到第 1 集 · {percent}%</div>
          </div>
        ))}
      </div>
    </div>
  );
}

function SectionTitle({ title, hint }: { title: string; hint?: string }) {
  return (
    <div className="flex items-baseline gap-2 px-0.5">
      <b className="text-mini font-bold tracking-tight text-fg">{title}</b>
      {hint ? <span className="truncate text-kicker text-fg3">{hint}</span> : null}
    </div>
  );
}

/** 没有数据时的占位卡：只画底色和片名占位，让模块块头可见。 */
const PLACEHOLDERS: PreviewVod[] = [
  { id: 1, name: '—' },
  { id: 2, name: '—' },
  { id: 3, name: '—' },
];

/** 封面：有图用图，加载失败自动收回，露出令牌渐变兜底，避免出现裂图图标。 */
function Cover({ src, id }: { src?: string; id: number }) {
  return (
    <>
      <div className="absolute inset-0" style={{ background: `var(--sf-poster-${(id % TONES) + 1})` }} />
      {src ? (
        <img
          src={src}
          alt=""
          className="relative h-full w-full object-cover"
          onError={(e) => {
            e.currentTarget.style.display = 'none';
          }}
        />
      ) : null}
    </>
  );
}

/** 底栏：按配置渲染；关掉图标后只剩文字，字号放大一档。 */
function Dock({ icons, tabs }: { icons: boolean; tabs: PreviewDock[] }) {
  const visible = tabs.filter((t) => t.visible);
  return (
    <div className={`flex items-stretch bg-tile px-1 ${icons ? 'pb-2 pt-2' : 'py-1.5'}`}>
      {visible.map((t, i) => (
        <span
          key={`${t.label}-${i}`}
          className={`flex flex-1 flex-col items-center gap-0.5 ${
            i === 0 ? 'font-bold text-fg' : 'text-fg3'
          } ${icons ? 'text-kicker' : 'text-micro'}`}
        >
          {icons ? <TabIcon icon={t.icon} className="h-4 w-4" /> : null}
          {t.label}
        </span>
      ))}
    </div>
  );
}
