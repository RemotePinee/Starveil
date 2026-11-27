import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { PreviewBanner, PreviewBlock, PreviewGroup, PreviewLink, PreviewVod } from './PhonePreview';
import { WebTrailerPreview, type PreviewTrailerConfig } from './WebTrailerPreview';

export type WebPreviewProps = {
  banners: PreviewBanner[];
  links: PreviewLink[];
  featured: PreviewGroup;
  blocks: PreviewBlock[];
  hot: PreviewGroup;
  guess: PreviewGroup;
  topics?: PreviewVod[];
  lives?: PreviewVod[];
  modules: string[];
  trailer?: PreviewTrailerConfig;
};

/** 模拟 1280px 桌面浏览器画布再等比缩放进中央预览区，避免窄容器误触手机布局。 */
const VIRTUAL_WIDTH = 1280;

export function WebPreview(props: WebPreviewProps) {
  const viewportRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const [boxWidth, setBoxWidth] = useState(0);
  const [contentH, setContentH] = useState(0);

  useEffect(() => {
    const node = viewportRef.current;
    if (!node) return;
    const measure = () => setBoxWidth(node.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const node = contentRef.current;
    if (!node) return;
    const measure = () => setContentH(node.offsetHeight);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, [props.modules, props.blocks, props.banners, props.links, props.trailer]);

  const ratio = boxWidth > 0 ? Math.min(1, boxWidth / VIRTUAL_WIDTH) : 0.55;
  const scaledHeight = contentH > 0 ? Math.ceil(contentH * ratio) : undefined;
  const hasHero = props.modules[0] === 'banner';

  return (
    <div className="flex h-full min-h-0 w-full items-center justify-center">
      <div className="relative flex h-full max-h-full w-full max-w-screen-xl flex-col overflow-hidden rounded-card border border-line/40 bg-ink shadow-phone">
        <BrowserChrome />
        <div ref={viewportRef} className="relative min-h-0 flex-1 overflow-hidden">
          <div
            className="pointer-events-none absolute top-0 left-0 z-20"
            style={{ width: VIRTUAL_WIDTH, transform: `scale(${ratio})`, transformOrigin: 'top left' }}
          >
            <SiteHeader />
          </div>
          <div className="no-scrollbar h-full overflow-y-auto overflow-x-hidden">
            <div className="overflow-hidden" style={{ width: boxWidth || undefined, height: scaledHeight }}>
              <div
                ref={contentRef}
                className={hasHero ? 'pb-12' : 'pt-24 pb-12'}
                style={{ width: VIRTUAL_WIDTH, transform: `scale(${ratio})`, transformOrigin: 'top left' }}
              >
                {props.modules.map((module) => (
                  <WebModule key={module} module={module} {...props} />
                ))}
              </div>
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

/** 对齐真实 Web 顶栏：STARVEIL + 首页 / 片库 / 榜单 / 短剧 / 专题。 */
function SiteHeader() {
  return (
    <header className="h-20 bg-gradient-to-b from-ink/80 via-ink/35 to-transparent px-15 text-onimage">
      <div className="flex h-full items-center gap-10">
        <b className="flex shrink-0 items-center gap-2 text-lg font-extrabold tracking-wide">
          <span className="grid size-7 place-items-center rounded-poster bg-lime text-xs font-black text-ink">S</span>
          STARVEIL
        </b>
        <nav className="flex items-center gap-7 text-sm font-medium text-onimage/75">
          <span className="font-semibold text-onimage">首页</span>
          <span>片库</span>
          <span>榜单</span>
          <span>短剧</span>
          <span>专题</span>
        </nav>
        <div className="ml-auto flex items-center gap-4 text-sm text-onimage/80">
          <span className="rounded-pill bg-onimage/15 px-3 py-1 text-mini">搜索</span>
          <span className="grid size-7 place-items-center rounded-pill bg-onimage/15 text-mini" aria-hidden>☀</span>
          <span className="grid size-7 place-items-center rounded-pill bg-lime/80 text-xs font-bold text-ink" aria-hidden>U</span>
        </div>
      </div>
    </header>
  );
}

function WebModule({ module, ...props }: { module: string } & WebPreviewProps) {
  switch (module) {
    case 'banner':
      return <Hero banners={props.banners} />;
    case 'links':
      return (
        <Section>
          <LinkGrid links={props.links} />
        </Section>
      );
    case 'blocks':
      return props.blocks.length > 0 ? (
        <>
          {props.blocks.map((block) => (
            <BlockSection key={block.id} block={block} />
          ))}
        </>
      ) : (
        <BlockSection block={{ id: -1, title: '首页栏目', layout: 'row', vods: [] }} />
      );
    case 'featured':
      return (
        <MediaSection
          title={props.featured.title || '编辑精选'}
          subtitle={props.featured.subtitle}
          vods={props.featured.vods}
        />
      );
    case 'guess':
      return (
        <PortraitSection
          title={props.guess.title || '猜你喜欢'}
          subtitle={props.guess.subtitle}
          vods={props.guess.vods}
        />
      );
    case 'hot':
      return (
        <BlockSection
          block={{
            id: -2,
            title: props.hot.title || '热度榜',
            subtitle: props.hot.subtitle,
            layout: 'row',
            vods: props.hot.vods,
          }}
        />
      );
    case 'continue':
      return <PlaceholderRail title="继续观看" hint="登录后按观看进度展示" />;
    case 'topic':
      return <PlaceholderRail title="专题" hint="专题入口（无数据时不显示）" items={props.topics} />;
    case 'live':
      return <PlaceholderRail title="直播" hint="直播频道（无数据时不显示）" items={props.lives} />;
    case 'trailer':
      return <WebTrailerPreview trailer={props.trailer} />;
    default:
      return null;
  }
}

function Section({ children }: { children: ReactNode }) {
  return <section className="mt-12 px-15">{children}</section>;
}

function SectionHead({ title, subtitle }: { title: string; subtitle?: string }) {
  return (
    <div className="mb-4">
      <h2 className="truncate text-2xl font-bold leading-8 text-onimage">{title}</h2>
      {subtitle ? <p className="mt-1 truncate text-mini text-onimage/55">{subtitle}</p> : null}
    </div>
  );
}

function Hero({ banners }: { banners: PreviewBanner[] }) {
  const banner = banners[0];
  return (
    <section className="relative isolate aspect-[1.92/1] w-full overflow-hidden bg-ink">
      <WebCover src={banner?.pic} id={banner?.id ?? 0} />
      <div className="absolute inset-0 bg-gradient-to-t from-ink via-ink/30 to-transparent" />
      <div className="absolute inset-0 bg-gradient-to-r from-ink/70 via-transparent to-transparent" />
      <div className="absolute inset-x-0 bottom-8 px-15">
        <div className="max-w-2xl">
          <span className="inline-flex rounded-md bg-onimage/20 px-3 py-0.5 text-mini text-onimage backdrop-blur">
            精选推荐
          </span>
          <h1 className="mt-3 line-clamp-1 text-4xl font-extrabold tracking-tight text-onimage">
            {banner?.title || '今晚，看点好的'}
          </h1>
          <p className="mt-2 line-clamp-2 max-w-lg text-sm leading-6 text-onimage/65">
            {banner?.subtitle || '电影、剧集、短剧与直播，按你的节奏慢慢看。'}
          </p>
          <div className="mt-4 flex items-center gap-2.5">
            <span className="inline-flex h-9 items-center rounded-control bg-onimage px-5 text-sm font-bold text-ink">
              ▶ 播放
            </span>
            <span className="inline-flex h-9 items-center rounded-control bg-onimage/20 px-5 text-sm font-bold text-onimage">
              前往榜单 ↗
            </span>
            <span className="grid size-9 place-items-center rounded-full bg-onimage/20 text-onimage" aria-hidden>
              ♡
            </span>
          </div>
        </div>
      </div>
      <div className="absolute inset-x-0 bottom-3 flex justify-center gap-1">
        {banners.map((item, index) => (
          <i key={item.id} className={`h-1.5 rounded-pill ${index === 0 ? 'w-4 bg-onimage' : 'w-2 bg-onimage/30'}`} />
        ))}
      </div>
    </section>
  );
}

function LinkGrid({ links }: { links: PreviewLink[] }) {
  const list = links.slice(0, 4);
  if (list.length === 0) {
    return (
      <>
        <SectionHead title="快捷入口" subtitle="真实 Web 无栏目标题 · 留空时不显示，配置后直接出 4 列横卡" />
        <div className="grid grid-cols-4 gap-5">
          {Array.from({ length: 4 }, (_, index) => (
            <div
              key={index}
              className="flex aspect-video items-center justify-center rounded-poster border border-dashed border-line/60 bg-tile/20 text-kicker text-onimage/50"
            >
              {index === 0 ? '待配置' : null}
            </div>
          ))}
        </div>
      </>
    );
  }
  return (
    <div className="grid grid-cols-4 gap-5">
      {list.map((link, index) => (
        <div key={`${link.title}-${index}`} className="relative aspect-video overflow-hidden rounded-poster bg-tile2">
          <WebCover src={link.pic} id={index} />
          <div className="absolute inset-0 bg-gradient-to-t from-ink/90 via-ink/25 to-transparent" />
          <span className="absolute top-3 right-3 z-10 text-onimage/80">↗</span>
          <div className="absolute inset-x-4 bottom-3 z-10 min-w-0">
            <p className="truncate text-base font-semibold text-onimage">{link.title}</p>
            {link.subtitle ? <p className="mt-0.5 truncate text-mini text-onimage/60">{link.subtitle}</p> : null}
          </div>
        </div>
      ))}
    </div>
  );
}

function vodSubline(vod: PreviewVod, fallback: string): string {
  const blurb = vod.blurb?.trim() ?? '';
  if (blurb && blurb !== '暂无' && blurb !== '暂无简介') return blurb;
  const meta = [vod.year, vod.typeName].filter(Boolean).join(' · ');
  return meta || fallback;
}

/** 对齐真实 Web `BlockRail` / `SpotlightRail hot`：duet 两列、triptych 三列、row 全景单行横滑。 */
function BlockSection({ block }: { block: PreviewBlock }) {
  const isDuet = block.layout === 'grid2';
  const isTriptych = block.layout === 'grid3';
  const list = block.vods;

  if (isDuet || isTriptych) {
    const cols = isDuet ? 'grid-cols-2' : 'grid-cols-3';
    const aspect = isDuet ? 'aspect-[16/9.5]' : 'aspect-[16/10]';
    const visible = isDuet ? 4 : 6;
    const fallbackSub = isDuet ? '精选策展 · 沉浸巨幕' : '三联策展';
    return (
      <Section>
        <SectionHead title={block.title || '首页栏目'} subtitle={block.subtitle} />
        <div className={`grid gap-5 ${cols}`}>
          {list.length > 0
            ? list.slice(0, visible).map((vod) => (
                <div
                  key={vod.id}
                  className={`relative ${aspect} overflow-hidden rounded-poster bg-tile2 ring-1 ring-inset ring-onimage/10`}
                >
                  <WebCover src={vod.slide || vod.pic} id={vod.id} />
                  <div className="absolute inset-x-0 bottom-0 h-1/2 bg-gradient-to-t from-ink/85 via-ink/35 to-transparent" />
                  <div className="absolute inset-x-4 bottom-3 z-10 flex items-end justify-between gap-2">
                    <div className="min-w-0">
                      <p className="truncate text-sm font-bold text-onimage">{vod.name}</p>
                      <p className="mt-0.5 truncate text-micro text-onimage/65">
                        {vodSubline(vod, fallbackSub)}
                      </p>
                    </div>
                    {isDuet ? (
                      <span className="shrink-0 rounded-pill bg-onimage px-3 py-1 text-micro font-bold text-ink">
                        ▶ 立即观影
                      </span>
                    ) : null}
                  </div>
                </div>
              ))
            : Array.from({ length: isDuet ? 2 : 3 }, (_, idx) => <EmptyCard key={idx} showLabel={idx === 0} />)}
        </div>
      </Section>
    );
  }

  return (
    <Section>
      <SectionHead title={block.title || '首页栏目'} subtitle={block.subtitle} />
      <div className="flex gap-5 overflow-x-auto no-scrollbar">
        {list.length > 0
          ? list.slice(0, 8).map((vod) => (
              <div
                key={vod.id}
                className="relative aspect-video w-72 flex-none overflow-hidden rounded-poster bg-tile2 ring-1 ring-inset ring-onimage/10"
              >
                <WebCover src={vod.slide || vod.pic} id={vod.id} />
                <div className="absolute inset-x-0 bottom-0 h-1/2 bg-gradient-to-t from-ink/85 via-ink/35 to-transparent" />
                <div className="absolute inset-x-3.5 bottom-3 z-10 min-w-0">
                  <p className="truncate text-sm font-bold text-onimage">{vod.name}</p>
                </div>
              </div>
            ))
          : Array.from({ length: 4 }, (_, idx) => (
              <div key={idx} className="w-72 flex-none">
                <EmptyCard showLabel={idx === 0} />
              </div>
            ))}
      </div>
    </Section>
  );
}

function MediaSection({ title, subtitle, vods }: { title: string; subtitle?: string; vods: PreviewVod[] }) {
  return (
    <Section>
      <SectionHead title={title} subtitle={subtitle} />
      <div className="grid grid-cols-5 gap-x-5 gap-y-4">
        {vods.length > 0
          ? vods.slice(0, 10).map((vod) => (
              <div key={vod.id} className="min-w-0">
                <div className="relative aspect-[100/62] overflow-hidden rounded-poster bg-tile2 ring-1 ring-inset ring-onimage/10">
                  <WebCover src={vod.slide || vod.pic} id={vod.id} />
                  <span className="absolute inset-x-0 bottom-0 h-1/2 bg-gradient-to-t from-ink/60 to-transparent" />
                </div>
                <p className="mt-2 truncate text-sm leading-6 text-onimage">{vod.name}</p>
              </div>
            ))
          : Array.from({ length: 5 }, (_, idx) => <EmptyCard key={idx} showLabel={idx === 0} />)}
      </div>
    </Section>
  );
}

function PortraitSection({ title, subtitle, vods }: { title: string; subtitle?: string; vods: PreviewVod[] }) {
  return (
    <Section>
      <SectionHead title={title} subtitle={subtitle} />
      <div className="flex gap-5 overflow-x-auto no-scrollbar">
        {vods.length > 0
          ? vods.slice(0, 10).map((vod) => (
              <div key={vod.id} className="w-40 flex-none">
                <div className="relative aspect-[3/4] overflow-hidden rounded-poster bg-tile2 ring-1 ring-inset ring-onimage/10">
                  <WebCover src={vod.pic} id={vod.id} />
                  <span className="absolute inset-x-0 bottom-0 h-1/3 bg-gradient-to-t from-ink/55 to-transparent" />
                </div>
                <p className="mt-2 truncate text-sm leading-6 text-onimage">{vod.name}</p>
              </div>
            ))
          : Array.from({ length: 6 }, (_, idx) => (
              <div key={idx} className="w-40 flex-none">
                <EmptyCard portrait showLabel={idx === 0} />
              </div>
            ))}
      </div>
    </Section>
  );
}

function PlaceholderRail({ title, hint, items = [] }: { title: string; hint: string; items?: PreviewVod[] }) {
  return (
    <Section>
      <SectionHead title={title} subtitle={items.length === 0 ? hint : undefined} />
      <div className="grid grid-cols-5 gap-5">
        {items.length > 0
          ? items.slice(0, 5).map((item) => (
              <div key={item.id} className="min-w-0">
                <div className="relative aspect-[1.4] overflow-hidden rounded-poster bg-tile2 ring-1 ring-inset ring-onimage/10">
                  <WebCover src={item.pic} id={item.id} />
                </div>
                <p className="mt-2 truncate text-sm leading-6 text-onimage">{item.name}</p>
              </div>
            ))
          : Array.from({ length: 5 }, (_, index) => (
              <div key={index} className="min-w-0">
                <div className="flex aspect-[1.4] items-center justify-center rounded-poster border border-dashed border-line/60 bg-tile/20 text-kicker text-onimage/30">
                  {index === 0 ? hint : null}
                </div>
                <p className="mt-2 truncate text-sm leading-6 text-onimage/30">{index === 0 ? '待配置' : ' '}</p>
              </div>
            ))}
      </div>
    </Section>
  );
}

function EmptyCard({ portrait, showLabel }: { portrait?: boolean; showLabel: boolean }) {
  return (
    <div
      className={`flex ${portrait ? 'aspect-[3/4]' : 'aspect-video'} items-center justify-center rounded-poster border border-dashed border-line/60 bg-tile/20 text-kicker text-onimage/50`}
    >
      {showLabel ? '待配置' : null}
    </div>
  );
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
