/**
 * 手机预览：严格按客户端首页结构渲染（轮播 → 各模块 → 底栏）。
 *
 * 视觉参照 80c75fa7 的编排稿：手机 322px 宽、圆角 26px，
 * 顶部 logo + 搜索胶囊 + 筛选、分类 tabs、16:9 轮播（带圆点）、
 * 热度榜横排卡片（TOP 角标 + 片名 + 元信息）、猜你喜欢三列、
 * 底栏按 `bottom_tabs` 的顺序/图标/显隐渲染，关掉图标后只剩文字且字号放大。
 */
import { TabIcon } from './TabIcon';

export type PreviewVod = { id: number; name: string; pic?: string };
export type PreviewBanner = { id: number; title: string; pic: string };
export type PreviewLink = { title: string };
export type PreviewBlock = { id: number; title: string; layout: string; vods: PreviewVod[] };
export type PreviewDock = { label: string; icon: string; visible: boolean };

export type PhonePreviewProps = {
  dockIcons: boolean;
  dockTabs: PreviewDock[];
  banners: PreviewBanner[];
  links: PreviewLink[];
  featured: PreviewVod[];
  blocks: PreviewBlock[];
  hot: PreviewVod[];
  guess: PreviewVod[];
  modules: string[];
};

const CATEGORIES = ['推荐', '短剧', '电影', '剧集', '动漫'];
const TONES = 5;

/** 模块顺序与中文名；与客户端 HomeModule 枚举一致。 */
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
    <div className="flex h-full max-h-full items-stretch justify-center">
      <div className="flex w-phone max-h-full flex-col overflow-hidden rounded-phone bg-canvas shadow-2xl">
        <div className="flex min-h-0 flex-1 flex-col gap-2.5 overflow-hidden px-2.5 pt-2">
          <TopBar />
          <Tabs />

          {props.modules.map((m) => (
            <Section key={m} module={m} {...props} />
          ))}
        </div>

        <Dock icons={props.dockIcons} tabs={props.dockTabs} />
      </div>
    </div>
  );
}

function TopBar() {
  return (
    <>
      <div className="flex items-center gap-1.5 px-0.5">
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
      <div className="flex items-center gap-2.5 overflow-hidden px-0.5">
        {CATEGORIES.map((c, i) => (
          <span key={c} className={i === 0 ? 'text-micro font-bold text-fg' : 'text-kicker text-fg3'}>
            {c}
          </span>
        ))}
      </div>
    </>
  );
}

function Tabs() {
  return null;
}

function Section({ module, ...props }: { module: string } & PhonePreviewProps) {
  switch (module) {
    case 'banner':
      return props.banners[0] ? <BannerHero banner={props.banners[0]} /> : null;
    case 'featured':
      return props.featured.length > 0 ? <HotRow title="编辑精选" vods={props.featured} /> : null;
    case 'links':
      return props.links.length > 0 ? <Links links={props.links} /> : null;
    case 'blocks':
      return (
        <>
          {props.blocks.map((b) => (
            <HotRow key={b.id} title={b.title} vods={b.vods} meta />
          ))}
        </>
      );
    case 'hot':
      return props.hot.length > 0 ? <HotRow title="热度榜" vods={props.hot} ranked meta /> : null;
    case 'guess':
      return props.guess.length > 0 ? <Grid3 title="猜你喜欢" vods={props.guess} /> : null;
    case 'continue':
      return props.hot.length > 0 ? <HotRow title="继续观看" vods={props.hot.slice(0, 3)} /> : null;
    case 'topic':
    case 'live':
      return props.links.length > 0 ? (
        <HotRow title={MODULE_LABELS[module] ?? module} vods={props.hot.slice(0, 3)} />
      ) : null;
    default:
      return null;
  }
}

function BannerHero({ banner }: { banner: PreviewBanner }) {
  return (
    <div className="relative aspect-video w-full overflow-hidden rounded-poster bg-tile2">
      {banner.pic ? <img src={banner.pic} alt="" className="h-full w-full object-cover" /> : null}
      <div className="absolute inset-0 bg-gradient-to-t from-ink/80 via-ink/10 to-transparent" />
      <div className="absolute inset-x-2 bottom-2 z-10">
        <b className="block truncate text-micro font-bold text-white">{banner.title || '轮播'}</b>
      </div>
      <div className="absolute inset-x-0 bottom-1.5 z-10 flex justify-center gap-1">
        {[0, 1, 2].map((i) => (
          <i key={i} className={`h-0.5 rounded-pill ${i === 0 ? 'w-2.5 bg-white' : 'w-0.5 bg-white/50'}`} />
        ))}
      </div>
    </div>
  );
}

function Links({ links }: { links: PreviewLink[] }) {
  return (
    <div className="flex gap-1.5 overflow-hidden px-0.5">
      {links.slice(0, 5).map((l) => (
        <span key={l.title} className="truncate rounded-pill bg-tile px-2 py-1 text-kicker text-fg2">
          {l.title}
        </span>
      ))}
    </div>
  );
}

/** 横排卡片：热度榜/精选/专区共用。带 ranked 时左上角 TOP 角标。 */
function HotRow({ title, vods, ranked, meta }: { title: string; vods: PreviewVod[]; ranked?: boolean; meta?: boolean }) {
  return (
    <section className="flex flex-col gap-1.5">
      <div className="flex items-center gap-1.5 px-0.5">
        <b className="text-micro font-bold tracking-tight text-fg">{title}</b>
      </div>
      <div className="flex gap-1.5 overflow-hidden">
        {vods.slice(0, 4).map((v, i) => (
          <div key={`${v.id}-${i}`} className="w-hotcard shrink-0">
            <div
              className="relative aspect-[3/4.2] overflow-hidden rounded-poster"
              style={{ background: `var(--sf-poster-${(v.id % TONES) + 1})` }}
            >
              {v.pic ? (
                <img
                  src={v.pic}
                  alt=""
                  className="h-full w-full object-cover"
                  onError={(e) => {
                    e.currentTarget.style.display = 'none';
                  }}
                />
              ) : null}
              <div className="absolute inset-0 bg-gradient-to-t from-ink/70 via-transparent to-transparent" />
              {ranked ? (
                <span className="absolute left-1 top-1 z-10 rounded-tiny bg-tomato px-1 text-kicker font-extrabold text-white">
                  {i + 1}
                </span>
              ) : null}
              <span className="absolute inset-x-1 bottom-1 z-10 truncate text-kicker font-semibold text-white">
                {v.name}
              </span>
            </div>
            {meta ? <div className="mt-0.5 truncate font-mono text-kicker text-fg3">#{v.id}</div> : null}
          </div>
        ))}
      </div>
    </section>
  );
}

/** 三列网格：猜你喜欢。 */
function Grid3({ title, vods }: { title: string; vods: PreviewVod[] }) {
  return (
    <section className="flex flex-col gap-1.5">
      <b className="px-0.5 text-micro font-bold tracking-tight text-fg">{title}</b>
      <div className="grid grid-cols-3 gap-1.5">
        {vods.slice(0, 6).map((v, i) => (
          <div key={`${v.id}-${i}`} className="relative aspect-[3/4.2] overflow-hidden rounded-poster">
            <div
              className="absolute inset-0"
              style={{ background: `var(--sf-poster-${(v.id % TONES) + 1})` }}
            />
            {v.pic ? (
              <img
                src={v.pic}
                alt=""
                className="relative h-full w-full object-cover"
                onError={(e) => {
                  e.currentTarget.style.display = 'none';
                }}
              />
            ) : null}
            <div className="absolute inset-0 bg-gradient-to-t from-ink/70 via-transparent to-transparent" />
            <span className="absolute inset-x-1 bottom-1 z-10 truncate text-kicker font-semibold text-white">
              {v.name}
            </span>
          </div>
        ))}
      </div>
    </section>
  );
}

/** 底栏：按配置渲染；关掉图标后只剩文字，字号放大一档。 */
function Dock({ icons, tabs }: { icons: boolean; tabs: PreviewDock[] }) {
  const visible = tabs.filter((t) => t.visible);
  return (
    <div className={`flex items-stretch bg-tile ${icons ? 'pt-2 pb-2' : 'py-1.5'} px-1`}>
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
