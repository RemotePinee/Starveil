/**
 * iOS 首页预览的各模块区块：1:1 对齐 starveil-ios FeatureHome（HomeSections / HomePosterCard / HomeContinueRail）。
 *
 * 与 Android 的核心差异：
 * - 极简影院风 2:3 海报卡（120×180）片名压在海报左下渐变上，底部无多余文字行；
 * - 热度榜前 3 名用暖金圆形序号（ios-gold 令牌），4+ 为半透明深色圆；
 * - 编辑精选（值得一看）为 280×157.5 的 16:9 宽图横滑轨，片名与简介在图下；
 * - 快捷入口为毛玻璃胶囊横轨；专题为 220×124 宽图横轨；猜你喜欢为 3 列海报网格且无「全部 ›」；
 * - 直播与新片预告在 iOS 端未实现，跳过渲染。
 */
import { CaretRight, Play } from '@phosphor-icons/react';
import type { PreviewBlock, PreviewGroup, PreviewLink, PreviewVod } from './PhonePreview';
import { MODULE_LABELS } from './preview-labels';

export type IosSectionsData = {
  links: PreviewLink[];
  featured: PreviewGroup;
  blocks: PreviewBlock[];
  hot: PreviewGroup;
  guess: PreviewGroup;
  continueWatching: PreviewVod[];
  topics?: PreviewVod[];
};

const TONES = 5;

/** iOS 海报封面：无图或加载失败时回退到统一渐变占位，避免出现裂图。 */
export function IosCover({ src, id, topAlign }: { src?: string; id: number; topAlign?: boolean }) {
  return (
    <>
      <div className="absolute inset-0" style={{ background: `var(--sf-poster-${(id % TONES) + 1})` }} />
      {src ? (
        <img
          src={src}
          alt=""
          className={`relative h-full w-full object-cover ${topAlign ? 'object-top' : 'object-center'}`}
          onError={(e) => {
            e.currentTarget.style.display = 'none';
          }}
        />
      ) : null}
    </>
  );
}

/** 根据模块 key 渲染对应 iOS 区块；live / trailer / banner 由外层处理或跳过。 */
export function IosFeedSection({ module, data }: { module: string; data: IosSectionsData }) {
  switch (module) {
    case 'links':
      return <IosLinksRow links={data.links} />;
    case 'continue':
      return <IosContinueRail vods={data.continueWatching} />;
    case 'hot':
      return data.hot.vods.length > 0 ? (
        <IosRankSection title={data.hot.title || MODULE_LABELS.hot || '热度榜'} vods={data.hot.vods} />
      ) : (
        <IosEmptySection title={data.hot.title || MODULE_LABELS.hot || '热度榜'} variant="rank" showMore />
      );
    case 'featured':
      return data.featured.vods.length > 0 ? (
        <IosEditorialSection title={data.featured.title || MODULE_LABELS.featured || '编辑精选'} vods={data.featured.vods} />
      ) : (
        <IosEmptySection title={data.featured.title || MODULE_LABELS.featured || '编辑精选'} variant="wide" showMore />
      );
    case 'blocks':
      return data.blocks.length > 0 ? (
        <>
          {data.blocks.map((block) => (
            <IosBlockSection key={block.id} block={block} />
          ))}
        </>
      ) : (
        <IosEmptySection title={MODULE_LABELS.blocks || '首页栏目'} variant="rank" showMore />
      );
    case 'topic': {
      const list = data.topics ?? [];
      return list.length > 0 ? (
        <IosTopicSection vods={list} />
      ) : (
        <IosEmptySection
          title={MODULE_LABELS.topic || '专题'}
          variant="topic"
          hint="未配置 · 无数据时真机不显示"
        />
      );
    }
    case 'guess':
      return data.guess.vods.length > 0 ? (
        <IosGuessSection title={data.guess.title || MODULE_LABELS.guess || '猜你喜欢'} vods={data.guess.vods} />
      ) : (
        <IosEmptySection title={data.guess.title || MODULE_LABELS.guess || '猜你喜欢'} variant="grid3" />
      );
    default:
      return null;
  }
}

/** 区块标题行：对齐 HomeSectionHeader（20pt 左右边距 + title3.bold + 可选右侧「全部 ›」）。 */
function IosSectionHeader({
  title,
  showMore,
  hint,
}: {
  title: string;
  showMore?: boolean;
  hint?: string;
}) {
  return (
    <div className="flex items-baseline justify-between gap-2 px-5">
      <div className="flex min-w-0 items-baseline gap-2">
        <h3 className="truncate text-xl font-bold tracking-tight text-onimage">{title}</h3>
        {hint ? <span className="truncate text-kicker text-onimage/50">{hint}</span> : null}
      </div>
      {showMore ? (
        <span className="flex shrink-0 items-center gap-0.5 text-sm font-normal text-onimage/70">
          全部
          <CaretRight className="size-3.5" weight="bold" aria-hidden />
        </span>
      ) : null}
    </div>
  );
}

/** 极简影院风 2:3 海报卡（对齐 HomePosterCard.swift：片名压在左下暗渐变上）。 */
function IosPosterCard({
  vod,
  rank,
  fixedWidth,
}: {
  vod: PreviewVod;
  rank?: number;
  fixedWidth?: boolean;
}) {
  return (
    <div
      className={`relative aspect-[2/3] overflow-hidden rounded-poster bg-ios-surface shadow-card ${
        fixedWidth ? 'w-30 shrink-0' : 'w-full'
      }`}
    >
      <IosCover src={vod.pic} id={vod.id} />
      <div className="ios-poster-scrim pointer-events-none absolute inset-0" />
      {rank !== undefined ? (
        <span
          className={`absolute left-1.5 top-1.5 z-10 grid size-5.5 place-items-center rounded-pill text-kicker font-extrabold ${
            rank <= 3 ? 'bg-ios-gold text-ink' : 'bg-ios-oled/65 text-onimage'
          }`}
        >
          {rank}
        </span>
      ) : null}
      <span className="absolute inset-x-2 bottom-2 z-10 line-clamp-2 text-kicker font-semibold leading-snug text-onimage">
        {vod.name}
      </span>
    </div>
  );
}

/** 快捷入口：对齐 HomeLinksRow（横向毛玻璃胶囊条）。 */
function IosLinksRow({ links }: { links: PreviewLink[] }) {
  if (links.length === 0) {
    return (
      <div className="flex flex-col gap-2.5">
        <IosSectionHeader title={MODULE_LABELS.links || '快捷入口'} hint="还没有配置入口" />
        <div className="flex gap-2.5 overflow-hidden px-5">
          {[0, 1, 2].map((i) => (
            <span
              key={i}
              className="flex h-9 w-24 shrink-0 items-center justify-center rounded-pill border border-dashed border-onimage/25 bg-ios-surface/50 text-kicker text-onimage/45"
            >
              {i === 0 ? '待配置' : null}
            </span>
          ))}
        </div>
      </div>
    );
  }
  return (
    <div className="flex gap-2.5 overflow-hidden px-5">
      {links.slice(0, 6).map((item, idx) => (
        <span
          key={`${item.title}-${idx}`}
          className="ios-glass-pill flex shrink-0 items-center gap-2 rounded-pill px-3.5 py-2"
        >
          {item.pic ? (
            <span className="relative size-5.5 shrink-0 overflow-hidden rounded-md bg-ios-surface">
              <IosCover src={item.pic} id={idx} />
            </span>
          ) : null}
          <span className="whitespace-nowrap text-xs font-semibold text-onimage">{item.title}</span>
        </span>
      ))}
    </div>
  );
}

/** 热度榜：对齐 HomeRankRow（120×180 海报横轨 + 暖金前三圆标）。 */
function IosRankSection({ title, vods }: { title: string; vods: PreviewVod[] }) {
  return (
    <div className="flex flex-col gap-3">
      <IosSectionHeader title={title} showMore />
      <div className="flex gap-3 overflow-hidden px-5">
        {vods.slice(0, 4).map((vod, idx) => (
          <IosPosterCard key={`${vod.id}-${idx}`} vod={vod} rank={idx + 1} fixedWidth />
        ))}
      </div>
    </div>
  );
}

/** 编辑精选（值得一看）：对齐 HomeEditorialRow（280×157.5 16:9 宽图 + 底部片名与简介）。 */
function IosEditorialSection({ title, vods }: { title: string; vods: PreviewVod[] }) {
  return (
    <div className="flex flex-col gap-3">
      <IosSectionHeader title={title} showMore />
      <div className="flex gap-3.5 overflow-hidden px-5">
        {vods.slice(0, 3).map((vod, idx) => {
          const desc = vod.blurb || vod.remarks || '';
          return (
            <div key={`${vod.id}-${idx}`} className="w-70 shrink-0">
              <div className="relative aspect-video w-full overflow-hidden rounded-card bg-ios-surface shadow-card">
                <IosCover src={vod.slide || vod.pic} id={vod.id} />
                <div className="ios-poster-scrim pointer-events-none absolute inset-0" />
              </div>
              <div className="mt-1.5 truncate text-xs font-medium text-onimage">{vod.name}</div>
              {desc ? <div className="mt-0.5 truncate text-kicker text-onimage/65">{desc}</div> : null}
            </div>
          );
        })}
      </div>
    </div>
  );
}

/** 首页栏目：对齐 HomeScreen（row 为 120×180 横轨，否则 3 列海报网格）。 */
function IosBlockSection({ block }: { block: PreviewBlock }) {
  const title = block.title || MODULE_LABELS.blocks || '首页栏目';
  if (block.vods.length === 0) {
    return <IosEmptySection title={title} variant={block.layout === 'row' ? 'rank' : 'grid3'} showMore />;
  }
  return (
    <div className="flex flex-col gap-3">
      <IosSectionHeader title={title} showMore />
      {block.layout === 'row' ? (
        <div className="flex gap-3 overflow-hidden px-5">
          {block.vods.slice(0, 4).map((vod, idx) => (
            <IosPosterCard key={`${vod.id}-${idx}`} vod={vod} fixedWidth />
          ))}
        </div>
      ) : (
        <div className="grid grid-cols-3 gap-3 px-5">
          {block.vods.slice(0, 6).map((vod, idx) => (
            <IosPosterCard key={`${vod.id}-${idx}`} vod={vod} />
          ))}
        </div>
      )}
    </div>
  );
}

/** 专题横轨：对齐 HomeTopicRow（220×124 宽图，无「全部 ›」）。 */
function IosTopicSection({ vods }: { vods: PreviewVod[] }) {
  return (
    <div className="flex flex-col gap-3">
      <IosSectionHeader title={MODULE_LABELS.topic || '专题'} />
      <div className="flex gap-3 overflow-hidden px-5">
        {vods.slice(0, 3).map((topic, idx) => (
          <div key={`${topic.id}-${idx}`} className="w-55 shrink-0">
            <div className="relative aspect-[220/124] w-full overflow-hidden rounded-card bg-ios-surface shadow-card">
              <IosCover src={topic.pic} id={topic.id} />
              <div className="ios-poster-scrim pointer-events-none absolute inset-0" />
            </div>
            <div className="mt-1.5 truncate text-xs font-semibold text-onimage">{topic.name}</div>
          </div>
        ))}
      </div>
    </div>
  );
}

/** 猜你喜欢：对齐 HomeScreen（3 列 2:3 影院海报网格，无「全部 ›」）。 */
function IosGuessSection({ title, vods }: { title: string; vods: PreviewVod[] }) {
  return (
    <div className="flex flex-col gap-3">
      <IosSectionHeader title={title} />
      <div className="grid grid-cols-3 gap-3 px-5">
        {vods.slice(0, 6).map((vod, idx) => (
          <IosPosterCard key={`${vod.id}-${idx}`} vod={vod} />
        ))}
      </div>
    </div>
  );
}

/** 继续观看：对齐 HomeContinueRail（280×157.5 宽图 + 底部 44pt 渐进模糊播放进度条）。 */
function IosContinueRail({ vods }: { vods: PreviewVod[] }) {
  if (vods.length === 0) {
    return <IosEmptySection title="继续观看" variant="wide" hint="客户端按用户进度显示" />;
  }
  return (
    <div className="flex flex-col gap-3">
      <IosSectionHeader title="继续观看" />
      <div className="flex gap-3.5 overflow-hidden px-5">
        {vods.slice(0, 3).map((vod, idx) => (
          <div key={`${vod.id}-${idx}`} className="w-70 shrink-0">
            <div className="relative aspect-video w-full overflow-hidden rounded-card bg-ios-surface shadow-card">
              <IosCover src={vod.slide || vod.pic} id={vod.id} />
              <div className="ios-continue-strip absolute inset-x-0 bottom-0 flex h-11 items-end px-2.5 pb-1.5">
                <div className="flex items-center gap-1.5">
                  <Play weight="fill" className="size-3 text-onimage" aria-hidden />
                  <span className="relative h-1 w-8 overflow-hidden rounded-pill bg-onimage/30">
                    <span className="block h-full w-3.5 rounded-pill bg-onimage" />
                  </span>
                  <span className="text-kicker text-onimage/90">12:36</span>
                </div>
              </div>
            </div>
            <div className="mt-1.5 truncate text-xs font-medium text-onimage">{vod.name}</div>
            <div className="mt-0.5 truncate text-kicker text-onimage/65">第1集 · 已看 12:36</div>
          </div>
        ))}
      </div>
    </div>
  );
}

/** 未配置内容时的影院暗色虚线占位。 */
function IosEmptySection({
  title,
  variant,
  showMore,
  hint = '还没有配置影片',
}: {
  title: string;
  variant: 'rank' | 'wide' | 'topic' | 'grid3';
  showMore?: boolean;
  hint?: string;
}) {
  const frame =
    'flex items-center justify-center rounded-poster border border-dashed border-onimage/20 bg-ios-surface/40';
  return (
    <div className="flex flex-col gap-3">
      <IosSectionHeader title={title} showMore={showMore} hint={hint} />
      {variant === 'grid3' ? (
        <div className="grid grid-cols-3 gap-3 px-5">
          {[0, 1, 2].map((i) => (
            <div key={i} className={`aspect-[2/3] ${frame}`}>
              {i === 1 ? <span className="text-kicker text-onimage/40">待配置</span> : null}
            </div>
          ))}
        </div>
      ) : (
        <div className="flex gap-3 overflow-hidden px-5">
          {[0, 1, 2].map((i) => (
            <div
              key={i}
              className={`shrink-0 ${frame} ${
                variant === 'wide'
                  ? 'aspect-video w-70 rounded-card'
                  : variant === 'topic'
                    ? 'aspect-[220/124] w-55 rounded-card'
                    : 'aspect-[2/3] w-30'
              }`}
            >
              {i === 0 ? <span className="text-kicker text-onimage/40">待配置</span> : null}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
