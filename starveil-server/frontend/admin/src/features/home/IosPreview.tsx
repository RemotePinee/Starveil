/**
 * iOS 首页预览：以 390×845 真机逻辑坐标系等比缩放，1:1 复刻 starveil-ios（iOS 26 极简影院风）。
 *
 * 对齐源码：
 * - HomeTopBar.swift：悬浮「首页 ⌄」+ 右上角 AI / 筛选 / 头像三个 40×40 毛玻璃圆钮；
 * - HomeHeroCarousel.swift：全出血影院轮播 + 底部渐进毛玻璃雾 + 居中大标题 + 纯白播放胶囊 + 详情圆钮 + 胶囊指示点；
 * - StarveilRootView.swift：iOS 26 原生悬浮液态玻璃底栏（左「首页 / 短剧」胶囊 + 右独立「搜索」圆钮），不吃后台 Dock 配置。
 */
import { useEffect, useRef, useState } from 'react';
import {
  CaretDown,
  FilmStrip,
  Funnel,
  House,
  Info,
  MagnifyingGlass,
  Play,
  User,
} from '@phosphor-icons/react';
import type { PreviewBanner, PreviewBlock, PreviewGroup, PreviewLink, PreviewVod } from './PhonePreview';
import { IosCover, IosFeedSection } from './IosPreviewSections';
import { StarveilAiGlyph } from './preview-empty';

export type IosPreviewProps = {
  banners: PreviewBanner[];
  links: PreviewLink[];
  featured: PreviewGroup;
  blocks: PreviewBlock[];
  hot: PreviewGroup;
  guess: PreviewGroup;
  continueWatching: PreviewVod[];
  topics?: PreviewVod[];
  modules: string[];
};

/** iPhone 15/16/17 Pro 逻辑宽高（9:19.5），与 SwiftUI 全部 pt 常量一一对应。 */
const VIRTUAL_W = 390;
const VIRTUAL_H = 845;

export function IosPreview(props: IosPreviewProps) {
  const screenRef = useRef<HTMLDivElement>(null);
  const [boxWidth, setBoxWidth] = useState(0);

  useEffect(() => {
    const node = screenRef.current;
    if (!node) return;
    const measure = () => setBoxWidth(node.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  const scale = boxWidth > 0 ? boxWidth / VIRTUAL_W : 0.72;
  const hasBanner = props.modules.includes('banner');
  const feedModules = props.modules.filter((m) => m !== 'banner' && m !== 'live' && m !== 'trailer');

  return (
    <div className="flex h-full min-h-0 items-center justify-center">
      <div className="flex h-full max-h-full w-auto flex-col overflow-hidden rounded-phone bg-tile p-1.5 shadow-phone">
        <div
          ref={screenRef}
          className="ios-cinema-bg relative aspect-[9/19.5] h-full w-auto overflow-hidden rounded-phone text-onimage"
        >
          <div
            className="relative overflow-hidden"
            style={{
              width: VIRTUAL_W,
              height: VIRTUAL_H,
              transform: `scale(${scale})`,
              transformOrigin: 'top left',
            }}
          >
            {/* 可滚动内容区：全出血 Hero + 各模块流 */}
            <div className="no-scrollbar h-full overflow-y-auto overflow-x-hidden">
              {hasBanner ? (
                <IosHeroCarousel banners={props.banners} />
              ) : (
                <div className="h-28 shrink-0" />
              )}

              <div className={`flex flex-col gap-7 pb-28 ${hasBanner ? 'pt-3' : 'pt-2'}`}>
                {feedModules.map((module) => (
                  <IosFeedSection key={module} module={module} data={props} />
                ))}
              </div>
            </div>

            {/* 顶部悬浮层：状态栏（灵动岛）+ HomeTopBar */}
            <div className="pointer-events-none absolute inset-x-0 top-0 z-20">
              <IosStatusBar />
              <IosTopBar />
            </div>

            {/* 底部悬浮层：iOS 26 原生液态玻璃底栏（固定首页/短剧 + 独立搜索圆钮） */}
            <IosLiquidTabBar />
          </div>
        </div>
      </div>
    </div>
  );
}

/** 顶部状态栏与灵动岛。 */
function IosStatusBar() {
  return (
    <div className="flex items-center justify-between px-7 pb-1 pt-3.5 text-onimage">
      <span className="w-16 text-sm font-semibold tracking-tight tabular-nums">9:41</span>
      <span className="h-8 w-28 rounded-pill bg-ios-oled" aria-hidden />
      <div className="flex w-16 items-center justify-end gap-1.5" aria-hidden>
        <svg viewBox="0 0 18 12" className="h-2.5 w-4 fill-current">
          <rect x="0" y="7" width="3" height="5" rx="0.8" />
          <rect x="4.5" y="5" width="3" height="7" rx="0.8" />
          <rect x="9" y="2.5" width="3" height="9.5" rx="0.8" />
          <rect x="13.5" y="0" width="3" height="12" rx="0.8" />
        </svg>
        <svg viewBox="0 0 16 12" className="h-2.5 w-3.5 fill-current">
          <path d="M8 9.2a1.4 1.4 0 1 1 0 2.8 1.4 1.4 0 0 1 0-2.8Zm-3.6-2.4a5.2 5.2 0 0 1 7.2 0l-1.1 1.2a3.6 3.6 0 0 0-5 0L4.4 6.8Zm-2.8-2.8a9 9 0 0 1 12.8 0l-1.1 1.1a7.4 7.4 0 0 0-10.6 0L1.6 4Z" />
        </svg>
        <svg viewBox="0 0 25 12" className="h-3 w-6">
          <rect
            x="0.7"
            y="1"
            width="20.6"
            height="10"
            rx="2.6"
            fill="none"
            stroke="currentColor"
            strokeOpacity="0.45"
            strokeWidth="1.2"
          />
          <rect x="2.4" y="2.6" width="17.2" height="6.8" rx="1.4" fill="currentColor" />
          <path d="M22.8 4.2v3.6a1.3 1.3 0 0 0 0-3.6Z" fill="currentColor" fillOpacity="0.55" />
        </svg>
      </div>
    </div>
  );
}

/** 首页悬浮顶栏：对齐 HomeTopBar.swift（左侧频道触发器 + 右侧三颗 40×40 毛玻璃圆钮）。 */
function IosTopBar() {
  return (
    <div className="flex items-center justify-between px-5 pt-2">
      <div className="flex items-center gap-1.5">
        <span className="text-2xl font-bold tracking-tight text-onimage drop-shadow-sm">首页</span>
        <CaretDown className="size-3.5 text-onimage/75" weight="bold" aria-hidden />
      </div>
      <div className="flex items-center gap-2.5">
        <span className="ios-glass-circle relative grid size-10 place-items-center rounded-pill">
          <StarveilAiGlyph />
        </span>
        <span className="ios-glass-circle grid size-10 place-items-center rounded-pill text-onimage">
          <Funnel className="size-4.5" aria-hidden />
        </span>
        <span className="ios-glass-circle grid size-10 place-items-center rounded-pill text-onimage">
          <User weight="fill" className="size-4.5" aria-hidden />
        </span>
      </div>
    </div>
  );
}

/** 全出血影院轮播：对齐 HomeHeroCarousel.swift（65% 屏高 + 底部渐进模糊雾 + 播放/详情 + 指示点）。 */
function IosHeroCarousel({ banners }: { banners: PreviewBanner[] }) {
  const banner = banners[0];
  if (!banner) {
    return (
      <div className="flex h-138 w-full flex-col items-center justify-end bg-ios-surface/40 px-5 pb-8">
        <div className="flex h-36 w-full items-center justify-center rounded-card border border-dashed border-onimage/25 text-xs text-onimage/45">
          轮播 · 待配置
        </div>
      </div>
    );
  }
  const dotCount = Math.min(Math.max(banners.length, 3), 6);

  return (
    <div className="relative h-138 w-full shrink-0 overflow-hidden bg-ios-surface">
      <IosCover src={banner.pic} id={banner.id} topAlign />
      <div className="ios-hero-blur pointer-events-none absolute inset-0" />
      <div className="ios-hero-scrim pointer-events-none absolute inset-0" />

      <div className="absolute inset-x-5 bottom-4 z-10 flex flex-col items-center text-center">
        <h2 className="line-clamp-2 max-w-70 text-3xl font-extrabold leading-tight tracking-tight text-onimage drop-shadow-sm">
          {banner.title || '轮播'}
        </h2>
        {banner.subtitle ? (
          <p className="mt-1.5 max-w-75 truncate text-xs font-medium text-onimage/75">{banner.subtitle}</p>
        ) : null}

        <div className="mt-3.5 flex items-center justify-center gap-2.5">
          <span className="flex h-12 items-center justify-center gap-2 rounded-pill bg-onimage px-13 text-base font-semibold text-ink shadow-card">
            <Play weight="fill" className="size-4" aria-hidden />
            播放
          </span>
          <span className="ios-glass-circle grid size-12 place-items-center rounded-pill text-onimage">
            <Info className="size-5.5" aria-hidden />
          </span>
        </div>

        <div className="mt-4 flex items-center justify-center gap-1.5" aria-hidden>
          {Array.from({ length: dotCount }, (_, idx) => (
            <span
              key={idx}
              className={`h-1.25 rounded-pill ${idx === 0 ? 'w-5 bg-onimage' : 'w-1.25 bg-onimage/35'}`}
            />
          ))}
        </div>
      </div>
    </div>
  );
}

/** iOS 26 原生悬浮液态玻璃底栏：固定左「首页 / 短剧」双 Tab + 右独立搜索圆钮。 */
function IosLiquidTabBar() {
  return (
    <div className="ios-tabbar-fade pointer-events-none absolute inset-x-0 bottom-0 z-20 px-5 pb-2 pt-8">
      <div className="flex items-center justify-between">
        <div className="ios-liquid-tabbar flex items-center gap-0.5 rounded-pill p-1">
          <span className="flex flex-col items-center justify-center rounded-pill bg-onimage/15 px-6 py-1.5 text-onimage">
            <House weight="fill" className="size-5.5" aria-hidden />
            <span className="mt-0.5 text-kicker font-semibold leading-none">首页</span>
          </span>
          <span className="flex flex-col items-center justify-center rounded-pill px-6 py-1.5 text-onimage/85">
            <FilmStrip className="size-5.5" aria-hidden />
            <span className="mt-0.5 text-kicker font-medium leading-none">短剧</span>
          </span>
        </div>
        <span className="ios-liquid-tabbar grid size-14.5 place-items-center rounded-pill text-onimage">
          <MagnifyingGlass className="size-6" weight="bold" aria-hidden />
        </span>
      </div>
      <div className="mt-2.5 flex justify-center" aria-hidden>
        <span className="h-1.25 w-34 rounded-pill bg-onimage/85" />
      </div>
    </div>
  );
}
