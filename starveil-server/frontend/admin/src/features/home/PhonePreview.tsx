/**
 * 手机预览：按客户端首页真实结构渲染，卡片比例与信息层级照抄 feature/home。
 *
 * 从客户端源码取到的关键数值：
 * - 轮播：整宽 16:9，标题压在左下、圆点在右下，图上有一层自下而上的渐变；
 * - 编辑精选：横向滑动，卡片宽高比 0.72，**片名在图片下方**，不压在海报上；
 * - 热度榜：横向滑动，海报 0.66，左上角名次角标，片名 + 元信息都在海报下方；
 * - 首页栏目：网格，`grid2` 两列、其它三列，海报 0.66 + 片名在下；
 * - 猜你喜欢：三列海报网格，片名在下；
 * - 快捷入口：每行 2 个 16:9 卡片，背景图 + 底部渐变 + 标题压在图上。
 */
import { TabIcon } from './TabIcon';
import { MODULE_LABELS } from './preview-labels';
import { EmptyBanner, EmptyLinks, EmptySection, SectionTitle } from './preview-empty';

export type PreviewVod = {
  id: number;
  name: string;
  pic?: string;
  slide?: string;
  year?: string;
  typeName?: string;
  blurb?: string;
  remarks?: string;
  score?: string;
};
export type PreviewBanner = { id: number; title: string; subtitle?: string; pic: string };
export type PreviewLink = { title: string; subtitle?: string; pic?: string };
export type PreviewBlock = { id: number; title: string; subtitle?: string; layout: string; vods: PreviewVod[] };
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
  topics?: PreviewVod[];
  lives?: PreviewVod[];
  modules: string[];
};

/** 一个位置的标题 + 副标题 + 影片：标题来自后台配置（留空时用默认文案）。 */
export type PreviewGroup = { title: string; subtitle?: string; vods: PreviewVod[] };

const CATEGORIES = ['推荐', '短剧', '电影', '剧集', '动漫'];
const TONES = 5;

export function PhonePreview(props: PhonePreviewProps) {
  return (
    <div className="flex h-full min-h-0 items-center justify-center">
      {/*
       * 流体尺寸：按高度定宽（h-full + aspect + w-auto），窗口变矮手机跟着变小，
       * 变高变大，始终维持 9:19.5 真机比例。
       *
       * 原来写死 w-phone（322px），所以无论窗口多大都是同一个尺寸，
       * 在宽屏上看着像一张贴纸。之前那次"撑满高度被拉长"是因为只有 h-full
       * 没有 aspect；这次两者一起给，比例就锁住了。
       */}
      <div className="flex h-full max-h-full w-auto flex-col overflow-hidden rounded-phone bg-tile p-1.5 shadow-phone">
        <div className="flex aspect-[9/19.5] h-full w-auto flex-col overflow-hidden rounded-phone bg-canvas">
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
    /*
     * 每个 case 在没配内容时都给占位而不是 null：预览要回答「这个模块在这里、
     * 长这样」，返回 null 会让选中的模块凭空消失，操作者会以为选中没生效。
     */
    case 'banner':
      return props.banners[0] ? (
        <BannerHero banner={props.banners[0]} />
      ) : (
        <EmptyBanner />
      );
    case 'featured':
      /* 客户端 EditorialRow = Row + 2 列，不是横滑；宽度各占一半 */
      return props.featured.vods.length > 0 ? (
        <PosterGrid title={props.featured.title} vods={props.featured.vods.slice(0, 2)} columns={2} />
      ) : (
        <EmptySection title={props.featured.title || (MODULE_LABELS.featured ?? module)} card="editorial" />
      );
    case 'links':
      return props.links.length > 0 ? <LinkGrid links={props.links} /> : <EmptyLinks />;
    case 'blocks':
      /* 首页栏目一屏可能有好几个，空的时候整体给一块，不要每个都画一遍 */
      /* 客户端首页栏目是 LazyRow 横滑（BLOCK_CARD_WIDTH = 84dp ≈ 21.5% 屏宽），
         不是 3 列栅格；只有 grid2 配置才排两列 */
      return props.blocks.length > 0 ? (
        <>
          {props.blocks.map((b) =>
            b.layout === 'grid2' ? (
              <PosterGrid key={b.id} title={b.title} vods={b.vods} columns={2} />
            ) : (
              <ScrollRow key={b.id} title={b.title} vods={b.vods.slice(0, 4)} card="block" />
            ),
          )}
        </>
      ) : (
        <EmptySection title={MODULE_LABELS.blocks ?? module} card="block" />
      );
    /*
     * 没配影片时也画一块占位：预览的职责是让人看到「这个模块存在、在这里、
     * 是什么形态」，返回 null 会让选中的模块在预览里凭空消失，
     * 操作者会以为选中没生效（此前热度榜/猜你喜欢就是这个症状）。
     */
    case 'hot':
      return props.hot.vods.length > 0 ? (
        <ScrollRow title={props.hot.title} vods={props.hot.vods} card="rank" ranked />
      ) : (
        <EmptySection title={props.hot.title || (MODULE_LABELS.hot ?? module)} card="rank" />
      );
    case 'guess':
      return props.guess.vods.length > 0 ? (
        <PosterGrid title={props.guess.title} vods={props.guess.vods} columns={3} />
      ) : (
        <EmptySection title={props.guess.title || (MODULE_LABELS.guess ?? module)} card="grid" />
      );
      // 客户端按用户进度出内容，后台拿不到；没有数据时也画占位，否则看不出这个模块存在
      return <ContinueRow vods={props.continueWatching} />;
    /*
     * 专题与直播：只认各自真实发布的列表；禁止拿热度榜凑数。
     * 未配置时真实 App 整段隐藏，这里画虚线占位提示运营去对应菜单配置。
     */
    case 'topic':
    case 'live': {
      const label = MODULE_LABELS[module] ?? module;
      const list = (module === 'topic' ? props.topics : props.lives) ?? [];
      return list.length > 0 ? (
        <ScrollRow title={label} vods={list} card="discover" />
      ) : (
        <EmptySection title={label} card="discover" hint="未配置 · 无数据时真机不显示" />
      );
    }
    /*
     * 继续观看：客户端按用户播放进度出内容，后台拿不到真实数据，
     * 但模块本身要画出来——缺了它预览会比真机少一块，看不出这个模块开着。
     */
    case 'continue':
      return <ContinueRow vods={props.continueWatching} />;
    /*
     * 新片预告只做 Web：客户端没有对应组件，`home_modules` 里的 trailer
     * 会在 Android 的 HomeModule 映射层被丢弃。这里故意不画——
     * 画出来等于告诉运营「App 上也有」，而那一条谁都做不到。
     * 判定见 compose/model.ts 的 WEB_ONLY_MODULES。
     */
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

/** 横向滑动行：编辑精选 0.72 / 热度榜 0.66 + 名次 / 专题与直播 1.4 横图。 */
function ScrollRow({
  title,
  vods,
  card,
  ranked,
  hint,
}: {
  title: string;
  vods: PreviewVod[];
  card: 'editorial' | 'rank' | 'discover' | 'block';
  ranked?: boolean;
  hint?: string;
}) {
  const items = vods.slice(0, 4);
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={title} hint={hint} />
      <div className="flex gap-1.5 overflow-hidden">
        {items.map((v, i) => (
          /*
           * 宽度用屏宽百分比，不用固定像素：客户端是按栅格分栏的
           * （编辑精选/热度榜露 2 张半，继续观看露 2 张多一点），
           * 写死 62/66px 会和真机比例对不上——大屏预览里能塞下 4 张，
           * 实际上手机只有 2 张半。overflow-hidden 负责把超出的一张切掉，
           * 和客户端横滑的观感一致。
           */
          <div
            key={`${v.id}-${i}`}
            className={`shrink-0 ${card === 'block' ? 'w-[22%]' : card === 'rank' ? 'w-[30%]' : 'w-[25%]'}`}
          >
            <div
              className={`relative overflow-hidden rounded-card bg-tile2 ${
                card === 'discover' ? 'aspect-[1.4]' : card === 'editorial' ? 'aspect-[72/100]' : 'aspect-[66/100]'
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

/** 海报网格：首页栏目（2/3 列）与猜你喜欢（3 列），片名都在海报下方。 */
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
  /*
   * 有数据时按真实卡片画；没数据时改画虚线框。
   *
   * 之前空数据走 PLACEHOLDERS（带 Cover 的渐变块），在预览里看起来像
   * "已经加载出三张图"，实际后台一张都没有。占位必须一眼看出是空的。
   */
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title="继续观看" hint={vods.length === 0 ? '客户端按用户进度显示' : undefined} />
      <div className="flex items-start gap-1.5 overflow-hidden">
        {vods.length === 0
          ? [0, 1, 2].map((i) => (
              <div
                key={i}
                className="flex aspect-[16/10] w-[25%] shrink-0 items-center justify-center rounded-card border border-dashed border-line/60 bg-tile/30"
              >
                {i === 0 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
              </div>
            ))
          : vods.slice(0, 4).map((v, i) => (
              /*
               * 宽度 27%：客户端 CONTINUE_CARD_WIDTH = Spacing.xxl * 3 = 96dp，
               * 按 390dp 屏宽算是 27%，一屏约 3.6 张。之前写 44% 是两张半，
               * 卡片比真机大了一圈。
               */
              <div key={`${v.id}-${i}`} className="w-[25%] shrink-0">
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

/**
 * 未配置影片的模块占位。
 *
 * 形态跟着模块走：rank 是横滑宽卡（热度榜），grid 是竖排海报（猜你喜欢）。
 * 这样即便没内容，"这个模块长什么样"也看得出来，和真机布局一致。
 */
/**
 * 未配置影片的模块占位。
 *
 * 不用实心色块：一块灰矩形在预览里看起来像「图挂了」，反而比空白更糟。
 * 改成虚线框 + 一句提示——虚线明确表达「这里还没有内容」，
 * 而且和后端客户端的骨架色（--sf-tile2）拉开层次，不会误认成已加载。
 *
 * 形态跟着模块走：rank 是横滑宽卡（热度榜/专题/直播），grid 是竖排海报（猜你喜欢）。
 */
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
