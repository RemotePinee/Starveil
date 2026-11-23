import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { PreviewBanner, PreviewBlock, PreviewGroup, PreviewLink, PreviewVod } from './PhonePreview';

export type WebPreviewProps = {
  banners: PreviewBanner[];
  links: PreviewLink[];
  featured: PreviewGroup;
  blocks: PreviewBlock[];
  hot: PreviewGroup;
  guess: PreviewGroup;
  modules: string[];
};

type Scale = { compact: boolean; tablet: boolean; wide: boolean; large: boolean };

type Grid = { className: string; count: number };

/**
 * Web 预览：按真实 Web 首页的响应式断点与组件比例画。
 *
 * 数据与 App 预览共用同一份 rows；这里不读接口，也不做自己的布局：
 * - 轮播：2:1 全幅 Hero，底栏信息压在图上；
 * - 横版卡（blocks 的 land/hori/wide、featured、guess）：5 列、图 100:62；
 * - 竖版卡（其它 blocks、hot）：7 列、图 3:4；
 * - 快捷入口：4 列 16:9，标题压在图上。
 *
 * 断点按预览容器宽度算，而不是后台窗口宽度：中心栏窄到 767 时，
 * 真实 Web 同样会切成两列并隐藏导航。
 */
export function WebPreview(props: WebPreviewProps) {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);

  useEffect(() => {
    const node = ref.current;
    if (!node) return;
    const measure = () => setWidth(node.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  const scale: Scale = {
    compact: width > 0 && width < 768,
    tablet: width > 0 && width < 992,
    wide: width >= 1330,
    large: width >= 1024,
  };
  const hasHero = props.modules[0] === 'banner';

  return (
    <div className="flex h-full min-h-0 w-full items-center justify-center">
      <div
        ref={ref}
        className="relative flex h-full max-h-full w-full max-w-screen-xl flex-col overflow-hidden rounded-card border border-line/40 bg-ink shadow-phone"
      >
        <BrowserChrome />
        <div className="relative min-h-0 flex-1 overflow-hidden">
          <SiteHeader scale={scale} />
          <div className="no-scrollbar h-full overflow-y-auto">
            <div className={hasHero ? '' : 'pt-24'}>
              {props.modules.map((module) => (
                <WebModule key={module} module={module} scale={scale} {...props} />
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function BrowserChrome() {
  return (
    <div className="flex h-6 shrink-0 items-center gap-1.5 bg-tile px-3 text-kicker text-fg3">
      <span className="size-1.5 rounded-pill bg-tomato" aria-hidden />
      <span className="size-1.5 rounded-pill bg-lime" aria-hidden />
      <span className="size-1.5 rounded-pill bg-fg3/40" aria-hidden />
      <span className="ml-2 truncate rounded-pill bg-tile2 px-3 py-0.5 text-micro">starveil.xyz · 首页</span>
    </div>
  );
}

/** 76px 透明顶栏，压在 Hero 上；<=991 隐藏桌面导航（与 Web 的 sf-head 断点一致）。 */
function SiteHeader({ scale }: { scale: Scale }) {
  const gutter = scale.compact ? 'px-4' : 'px-14';
  return (
    <header className={`pointer-events-none absolute inset-x-0 top-0 z-20 h-16 text-onimage ${gutter}`}>
      <div className="flex h-full items-center gap-6">
        {scale.tablet ? <span className="text-lg text-onimage/80" aria-hidden>☰</span> : null}
        <b className="flex shrink-0 items-center gap-1.5 text-lg font-extrabold tracking-tight">
          星幕
          <i className="size-1.5 rounded-full bg-lime" aria-hidden />
        </b>
        {!scale.tablet ? (
          <nav className="flex items-center gap-7 text-sm text-onimage/80">
            <span className="text-onimage">首页</span>
            <span>片库</span>
            <span>榜单</span>
            <span>短剧</span>
            <span>专题</span>
            <span>直播</span>
          </nav>
        ) : null}
        <span className="ml-auto rounded-pill bg-onimage/15 px-3 py-1 text-mini text-onimage/80">搜索</span>
      </div>
    </header>
  );
}

function WebModule({ module, scale, ...props }: { module: string; scale: Scale } & WebPreviewProps) {
  switch (module) {
    case 'banner':
      return <Hero banners={props.banners} compact={scale.compact} />;
    case 'links':
      return (
        <Section scale={scale}>
          <LinkGrid links={props.links} scale={scale} />
        </Section>
      );
    case 'blocks':
      return props.blocks.length > 0 ? (
        <>
          {props.blocks.map((block) => (
            <BlockSection key={block.id} block={block} scale={scale} />
          ))}
        </>
      ) : (
        <BlockSection block={{ id: -1, title: '首页栏目', layout: 'row', vods: [] }} scale={scale} />
      );
    case 'featured':
      return <MediaSection title={props.featured.title || '编辑精选'} vods={props.featured.vods} scale={scale} />;
    /*
     * 猜你喜欢是竖卡、热度榜是横卡——与 C 端 SpotlightRail 的 portrait 判断一致
     * （那边只有 guess 走 PosterCard，其余走 MediaCard）。这两个 case 最初写反了，
     * 预览里竖横对调，运营照着预览调的版式到真站上全是错的。
     */
    case 'guess':
      return <PortraitSection title={props.guess.title || '猜你喜欢'} vods={props.guess.vods} scale={scale} />;
    case 'hot':
      return <BlockSection block={{ id: -2, title: props.hot.title || '热度榜', layout: 'row', vods: props.hot.vods }} scale={scale} />;
    case 'continue':
      return <PlaceholderRail title="继续观看" scale={scale} hint="登录后按观看进度展示" />;
    case 'topic':
      return <PlaceholderRail title="专题" scale={scale} hint="专题入口" />;
    case 'live':
      return <PlaceholderRail title="直播" scale={scale} hint="直播频道" />;
    case 'trailer':
      // 预告分类的片子只在 Web 首页这一行出现，规格与「编辑精选」同版式（16:9 横卡）。
      return <PlaceholderRail title="新片预告" scale={scale} hint="按后台配置的预告分类展示" />;
    default:
      return null;
  }
}

/** Web 的 page-shell：两侧 60px（窄屏 16px），最大宽度 1808。 */
function Section({
  scale,
  className = '',
  children,
}: {
  scale: Scale;
  className?: string;
  children: ReactNode;
}) {
  return (
    <section className={`mx-auto w-full ${scale.compact ? 'mt-10 px-4' : 'mt-14 px-14'} ${className}`}>
      {children}
    </section>
  );
}

function SectionHead({ title, more = true }: { title: string; more?: boolean }) {
  return (
    <div className="mb-4 flex items-baseline justify-between gap-4">
      <h2 className="truncate text-xl font-bold leading-8 text-onimage">{title}</h2>
      {more ? <span className="shrink-0 text-mini text-onimage/50">更多 ›</span> : null}
    </div>
  );
}

function Hero({ banners, compact }: { banners: PreviewBanner[]; compact: boolean }) {
  const banner = banners[0];
  return (
    <section className={`relative isolate overflow-hidden bg-ink ${compact ? 'aspect-[4/3]' : 'aspect-[2/1]'}`}>
      <WebCover src={banner?.pic} id={banner?.id ?? 0} />
      <div className="absolute inset-0 bg-gradient-to-t from-ink via-ink/25 to-transparent" />
      <div className="absolute inset-0 bg-gradient-to-r from-ink/65 via-transparent to-transparent" />
      <div className={`absolute inset-x-0 bottom-0 pb-12 ${compact ? 'px-4' : 'px-14'}`}>
        <div className="max-w-2xl">
          <span className="inline-flex rounded-md bg-onimage/20 px-3 py-0.5 text-mini text-onimage backdrop-blur">
            精选推荐
          </span>
          <h1 className="mt-3 line-clamp-1 text-4xl font-extrabold tracking-tight text-onimage">
            {banner?.title || '今晚，看点好的'}
          </h1>
          <p className="mt-2 line-clamp-2 max-w-lg text-sm leading-6 text-onimage/60">
            {banner?.subtitle || '电影、剧集、短剧与直播，按你的节奏慢慢看。'}
          </p>
          <div className="mt-4 flex items-center gap-2">
            <span className="inline-flex h-8 items-center rounded-control bg-onimage px-5 text-sm font-bold text-ink">▶ 播放</span>
            <span className="inline-flex h-8 items-center rounded-control bg-onimage/20 px-5 text-sm font-bold text-onimage">
              前往榜单 ↗
            </span>
            <span className="grid size-8 place-items-center rounded-full bg-onimage/20 text-onimage" aria-hidden>★</span>
          </div>
        </div>
      </div>
      <div className="absolute inset-x-0 bottom-1 flex justify-center gap-0.5">
        {banners.map((item, index) => (
          <i key={item.id} className={`h-1.5 rounded-pill ${index === 0 ? 'w-4 bg-onimage' : 'w-2 bg-onimage/30'}`} />
        ))}
      </div>
    </section>
  );
}

function LinkGrid({ links, scale }: { links: PreviewLink[]; scale: Scale }) {
  const list = links.slice(0, 4);
  const columns = scale.large ? 'grid-cols-4' : 'grid-cols-2';
  return (
    <div className={`grid gap-5 ${columns}`}>
      {list.length > 0
        ? list.map((link, index) => (
            <div
              key={`${link.title}-${index}`}
              className="group relative aspect-video min-w-0 overflow-hidden rounded-poster bg-tile2"
            >
              <WebCover src={link.pic} id={index} />
              <div className="absolute inset-0 bg-gradient-to-t from-ink/90 via-ink/25 to-transparent" />
              <span className="absolute right-3 top-3 z-10 text-onimage/80">↗</span>
              <div className="absolute inset-x-4 bottom-4 z-10 min-w-0">
                <p className="truncate text-xl font-semibold leading-tight text-onimage">{link.title}</p>
                {link.subtitle ? <p className="mt-1 truncate text-mini text-onimage/60">{link.subtitle}</p> : null}
              </div>
            </div>
          ))
        : Array.from({ length: scale.large ? 4 : 2 }, (_, index) => (
            <div
              key={index}
              className="flex aspect-video items-center justify-center rounded-poster border border-dashed border-line/60 bg-tile/20 text-kicker text-onimage/30"
            >
              {index === 0 ? '快捷入口 · 待配置' : null}
            </div>
          ))}
    </div>
  );
}

function BlockSection({ block, scale }: { block: PreviewBlock; scale: Scale }) {
  const isDuet = block.layout === 'grid2';
  const isTriptych = block.layout === 'grid3';
  const cols = isDuet
    ? scale.compact ? 'grid-cols-1' : 'grid-cols-2'
    : isTriptych
      ? scale.compact ? 'grid-cols-1' : scale.tablet ? 'grid-cols-2' : 'grid-cols-3'
      : landscapeGrid(scale).className;
  const aspect = isDuet ? 'aspect-[16/9]' : isTriptych ? 'aspect-[16/10]' : 'aspect-video';
  const visible = isDuet ? 4 : isTriptych ? 6 : landscapeGrid(scale).count;

  return (
    <Section scale={scale}>
      <SectionHead title={block.title || '首页栏目'} />
      <div className={`grid gap-4 ${cols}`}>
        {(block.vods.length > 0 ? block.vods.slice(0, visible) : []).map((vod) => (
          <div key={vod.id} className={`relative ${aspect} overflow-hidden rounded-md bg-tile2`}>
            <WebCover src={vod.slide || vod.pic} id={vod.id} />
            <div className="absolute inset-0 bg-gradient-to-t from-ink/90 via-ink/35 to-transparent" />
            <div className="absolute inset-x-3 bottom-3 z-10 min-w-0">
              <p className="truncate text-sm font-bold text-onimage">{vod.name}</p>
              {isDuet ? <p className="mt-0.5 truncate text-micro text-onimage/70">精选策展 · 沉浸巨幕</p> : null}
            </div>
          </div>
        ))}
        {block.vods.length === 0 ? <EmptyCard showLabel /> : null}
      </div>
    </Section>
  );
}

function MediaSection({ title, vods, scale }: { title: string; vods: PreviewVod[]; scale: Scale }) {
  const grid = landscapeGrid(scale);
  return (
    <Section scale={scale}>
      <SectionHead title={title} />
      <div className={`grid gap-x-4 gap-y-5 ${grid.className}`}>
        {vods.length > 0
          ? vods.slice(0, 10).map((vod) => <MediaCard key={vod.id} vod={vod} />)
          : Array.from({ length: grid.count }, (_, index) => <EmptyCard key={index} showLabel={index === 0} />)}
      </div>
    </Section>
  );
}

function PortraitSection({
  title,
  vods,
  scale,
  columns,
}: {
  title: string;
  vods: PreviewVod[];
  scale: Scale;
  columns?: 2 | 3;
}) {
  const grid = columns
    ? { className: columns === 2 ? 'grid-cols-2' : 'grid-cols-3', count: columns }
    : railGrid(scale);
  const visible = grid.count * (columns ? 2 : 1);
  return (
    <Section scale={scale}>
      {/* 默认文案由调用方给（`props.hot.title || '热度榜'` 那种）：写死在这里，
          「猜你喜欢」用它时标题会变成「热度榜」。 */}
      <SectionHead title={title} />
      <div className={`grid gap-x-5 gap-y-3 ${grid.className}`}>
        {vods.length > 0
          ? vods.slice(0, visible).map((vod) => <PosterCard key={vod.id} vod={vod} />)
          : Array.from({ length: grid.count }, (_, index) => <EmptyCard key={index} portrait showLabel={index === 0} />)}
      </div>
    </Section>
  );
}

/** 专题/直播/继续观看：后台没有对应用户数据，用同尺寸骨架占位，避免模块凭空消失。 */
function PlaceholderRail({ title, scale, hint }: { title: string; scale: Scale; hint: string }) {
  const grid = railGrid(scale);
  return (
    <Section scale={scale}>
      <SectionHead title={title} />
      <div className={`grid gap-x-5 gap-y-3 ${grid.className}`}>
        {Array.from({ length: grid.count }, (_, index) => (
          <div key={index} className="min-w-0">
            <div className="flex aspect-[1.4] items-center justify-center rounded-md border border-dashed border-line/60 bg-tile/20 text-kicker text-onimage/30">
              {index === 0 ? hint : null}
            </div>
            <p className="mt-2 truncate text-sm leading-6 text-onimage/30">{index === 0 ? '待配置' : ' '}</p>
          </div>
        ))}
      </div>
    </Section>
  );
}

function MediaCard({ vod }: { vod: PreviewVod }) {
  return (
    <div className="min-w-0">
      <div className="relative aspect-[100/62] overflow-hidden rounded-md bg-tile2">
        {/* 横卡：横图优先，没有横图时退回竖图（真站也是 cover 裁中间）。 */}
        <WebCover src={vod.slide || vod.pic} id={vod.id} />
        <span className="absolute inset-x-0 bottom-0 h-1/2 bg-gradient-to-t from-ink/45 to-transparent" />
      </div>
      <p className="mt-2 truncate text-sm leading-6 text-onimage">{vod.name}</p>
    </div>
  );
}

function PosterCard({ vod }: { vod: PreviewVod }) {
  return (
    <div className="min-w-0">
      <div className="relative aspect-[3/4] overflow-hidden rounded-md bg-tile2">
        <WebCover src={vod.pic} id={vod.id} />
        <span className="absolute inset-x-0 bottom-0 h-1/3 bg-gradient-to-t from-ink/45 to-transparent" />
      </div>
      <p className="mt-2 truncate text-sm leading-7 text-onimage">{vod.name}</p>
    </div>
  );
}

function EmptyCard({ portrait, showLabel }: { portrait?: boolean; showLabel: boolean }) {
  return (
    <div
      className={`flex ${portrait ? 'aspect-[3/4]' : 'aspect-[100/62]'} items-center justify-center rounded-md border border-dashed border-line/60 bg-tile/20 text-kicker text-onimage/30`}
    >
      {showLabel ? '待配置' : null}
    </div>
  );
}

function landscapeGrid(scale: Scale): Grid {
  if (scale.compact) return { className: 'grid-cols-2', count: 2 };
  if (scale.tablet) return { className: 'grid-cols-4', count: 4 };
  return { className: 'grid-cols-5', count: 5 };
}

/** 热度榜是横向 rail：<=991 四列、<=1329 五列、更宽七列。 */
function railGrid(scale: Scale): Grid {
  if (scale.compact) return { className: 'grid-cols-2', count: 2 };
  if (scale.tablet) return { className: 'grid-cols-4', count: 4 };
  if (scale.wide) return { className: 'grid-cols-7', count: 7 };
  return { className: 'grid-cols-5', count: 5 };
}

function WebCover({ src, id }: { src?: string; id: number }) {
  return (
    <>
      <div className="absolute inset-0" style={{ background: `var(--sf-poster-${(id % 5) + 1})` }} />
      {src ? (
        <img
          src={src}
          alt=""
          className="absolute inset-0 h-full w-full object-cover"
          onError={(event) => {
            event.currentTarget.style.display = 'none';
          }}
        />
      ) : null}
    </>
  );
}
