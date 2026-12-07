/**
 * Android 手机预览：1:1 对齐真实 Android feature/home（HomeTopBar / HomeBannerBackdrop / BannerHero / Dock）。
 *
 * 内容区块拆至 PhonePreviewSections.tsx，保持两份文件各在 250 行以内。
 */
import { MagnifyingGlass } from '@phosphor-icons/react';
import { PhoneFeedSection } from './PhonePreviewSections';
import { TabIcon } from './TabIcon';
import { EmptyBanner, PreviewCover, StarveilAiGlyph } from './preview-empty';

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

/** 一个位置的标题 + 副标题 + 影片：标题与副标题均来自后台配置。 */
export type PreviewGroup = { title: string; subtitle?: string; vods: PreviewVod[] };

const CATEGORIES = ['首页', '电影', '剧集', '动漫', '综艺纪录', 'Netflix'];

export function PhonePreview(props: PhonePreviewProps) {
  const bannerEnabled = props.modules.includes('banner');
  const firstBanner = bannerEnabled ? props.banners[0] : undefined;
  const bannerOnTop = props.modules[0] === 'banner';

  return (
    <div className="flex h-full min-h-0 items-center justify-center">
      <div className="flex h-full max-h-full w-auto flex-col overflow-hidden rounded-phone bg-tile p-1.5 shadow-phone">
        <div className="flex aspect-[9/19.5] h-full w-auto flex-col overflow-hidden rounded-phone bg-canvas">
          <div className="no-scrollbar flex min-h-0 flex-1 flex-col overflow-y-auto pb-3">
            {/* 顶部区域：轮播排首位且有图时，顶栏坐落在同图模糊底上与全宽贴边轮播融为一体 */}
            <div className="relative shrink-0 overflow-hidden">
              {bannerOnTop && firstBanner ? <BannerBackdrop pic={firstBanner.pic} id={firstBanner.id} /> : null}
              <TopBar overBanner={Boolean(bannerOnTop && firstBanner)} />
              {bannerOnTop ? (
                firstBanner ? (
                  <BannerHero banner={firstBanner} count={props.banners.length} blendTop />
                ) : (
                  <EmptyBanner />
                )
              ) : null}
            </div>

            <div className="flex flex-col gap-3 px-3 pt-2.5">
              {props.modules.map((m) => {
                if (m === 'banner' && bannerOnTop) return null;
                if (m === 'banner') {
                  return (
                    <div key={m} className="-mx-3">
                      {props.banners[0] ? (
                        <BannerHero banner={props.banners[0]} count={props.banners.length} />
                      ) : (
                        <EmptyBanner />
                      )}
                    </div>
                  );
                }
                return <PhoneFeedSection key={m} module={m} {...props} />;
              })}
            </div>
          </div>
          <Dock icons={props.dockIcons} tabs={props.dockTabs} />
        </div>
      </div>
    </div>
  );
}

/** 同图模糊背景：对应 Android HomeBannerBackdrop，承托状态栏/顶栏到轮播图之间的柔和过渡。 */
function BannerBackdrop({ pic, id }: { pic?: string; id: number }) {
  return (
    <div className="pointer-events-none absolute inset-0 overflow-hidden" aria-hidden>
      <div className="absolute inset-0 scale-125 blur-xl brightness-50">
        <PreviewCover src={pic} id={id} />
      </div>
      <div className="absolute inset-0 bg-ink/45" />
      <div className="android-backdrop-tail absolute inset-0" />
    </div>
  );
}

/** 顶栏：对应 Android HomeTopBar（星幕 AI 图标 + 右置放大镜搜索胶囊 + 筛选胶囊 + 分类行）。 */
function TopBar({ overBanner }: { overBanner: boolean }) {
  const pillCls = overBanner ? 'bg-onimage/18 text-onimage/90' : 'bg-tile text-fg3';
  const filterCls = overBanner ? 'bg-onimage/18 text-onimage' : 'bg-tile text-fg';

  return (
    <div className="relative z-10 flex shrink-0 flex-col gap-1.5 px-3 pb-1.5 pt-2.5">
      <div className="flex items-center gap-1.5">
        <StarveilAiGlyph className="size-6 shrink-0" />
        <div className={`flex h-6 flex-1 items-center justify-between rounded-pill px-2.5 text-kicker ${pillCls}`}>
          <span className="truncate">搜索影片、演员</span>
          <MagnifyingGlass className="size-3 shrink-0" aria-hidden />
        </div>
        <span className={`grid h-6 shrink-0 place-items-center rounded-pill px-2.5 text-kicker font-semibold ${filterCls}`}>
          筛选
        </span>
      </div>
      <div className="flex items-center gap-2.5 overflow-hidden px-0.5">
        {CATEGORIES.map((c, i) => (
          <span
            key={c}
            className={`shrink-0 whitespace-nowrap ${
              i === 0
                ? overBanner
                  ? 'text-mini font-bold text-onimage'
                  : 'text-mini font-bold text-fg'
                : overBanner
                  ? 'text-kicker text-onimage/75'
                  : 'text-kicker text-fg3'
            }`}
          >
            {c}
          </span>
        ))}
      </div>
    </div>
  );
}

/** 全宽贴边 16:9 轮播：顶部 30% 淡入同图模糊底（对应 bannerTopMask），右上角指示点，底部淡入页面底色，左下角标题 + 副标题。 */
function BannerHero({
  banner,
  count,
  blendTop = false,
}: {
  banner: PreviewBanner;
  count: number;
  blendTop?: boolean;
}) {
  const dots = Math.min(Math.max(count, 3), 6);
  return (
    <div className={`relative aspect-video w-full shrink-0 overflow-hidden ${blendTop ? '' : 'bg-tile2'}`}>
      <div className={`absolute inset-0 ${blendTop ? 'android-banner-top-mask' : ''}`}>
        <PreviewCover src={banner.pic} id={banner.id} />
        <div className="android-banner-bottom-fade pointer-events-none absolute inset-0" />
      </div>
      <div className="absolute inset-x-3 top-2 z-10 flex justify-end gap-1" aria-hidden>
        {Array.from({ length: dots }, (_, i) => (
          <i key={i} className={`h-1 rounded-pill ${i === 0 ? 'w-3 bg-onimage' : 'w-1 bg-onimage/45'}`} />
        ))}
      </div>
      <div className="absolute inset-x-3 bottom-1.5 z-10">
        <b className="block truncate text-sm font-bold leading-snug text-fg">{banner.title || '轮播'}</b>
        {banner.subtitle ? <span className="block truncate text-kicker text-fg3">{banner.subtitle}</span> : null}
      </div>
    </div>
  );
}

/** 底栏：按后台 bottom_tabs / bottom_tab_icons 渲染；关掉图标后仅画文字。 */
function Dock({ icons, tabs }: { icons: boolean; tabs: PreviewDock[] }) {
  const visible = tabs.filter((t) => t.visible);
  return (
    <div className={`flex items-stretch bg-tile px-1 ${icons ? 'pb-2 pt-2' : 'py-2'}`}>
      {visible.map((t, i) => (
        <span
          key={`${t.label}-${i}`}
          className={`flex flex-1 flex-col items-center gap-0.5 ${
            i === 0 ? 'font-bold text-fg' : 'text-fg3'
          } ${icons ? 'text-kicker' : 'text-mini'}`}
        >
          {icons ? <TabIcon icon={t.icon} className="h-4 w-4" /> : null}
          {t.label}
        </span>
      ))}
    </div>
  );
}
