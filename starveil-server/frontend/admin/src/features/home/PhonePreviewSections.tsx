/**
 * Android 手机预览的各模块内容区：对齐 feature/home 的 EditorialRow / RankRow / HomeBlockSection / PosterRows / ContinueRow。
 */
import type { PhonePreviewProps, PreviewLink, PreviewVod } from './PhonePreview';
import { MODULE_LABELS } from './preview-labels';
import { EmptyLinks, EmptySection, PreviewCover, SectionTitle } from './preview-empty';

export function PhoneFeedSection({ module, ...props }: { module: string } & PhonePreviewProps) {
  switch (module) {
    case 'featured':
      return props.featured.vods.length > 0 ? (
        <EditorialRow
          title={props.featured.title}
          subtitle={props.featured.subtitle}
          vods={props.featured.vods}
        />
      ) : (
        <EmptySection
          title={props.featured.title || (MODULE_LABELS.featured ?? module)}
          subtitle={props.featured.subtitle}
          card="editorial"
        />
      );
    case 'links':
      return props.links.length > 0 ? <LinkGrid links={props.links} /> : <EmptyLinks />;
    case 'blocks':
      return props.blocks.length > 0 ? (
        <>
          {props.blocks.map((b) =>
            b.layout === 'grid2' || b.layout === 'grid3' ? (
              <PosterGrid
                key={b.id}
                title={b.title}
                subtitle={b.subtitle}
                vods={b.vods}
                columns={b.layout === 'grid2' ? 2 : 3}
              />
            ) : (
              <ScrollRow key={b.id} title={b.title} subtitle={b.subtitle} vods={b.vods.slice(0, 4)} card="block" />
            ),
          )}
        </>
      ) : (
        <EmptySection title={MODULE_LABELS.blocks ?? module} card="block" />
      );
    case 'hot':
      return props.hot.vods.length > 0 ? (
        <ScrollRow title={props.hot.title} subtitle={props.hot.subtitle} vods={props.hot.vods} card="rank" ranked />
      ) : (
        <EmptySection
          title={props.hot.title || (MODULE_LABELS.hot ?? module)}
          subtitle={props.hot.subtitle}
          card="rank"
        />
      );
    case 'guess':
      return props.guess.vods.length > 0 ? (
        <PosterGrid
          title={props.guess.title}
          subtitle={props.guess.subtitle}
          vods={props.guess.vods}
          columns={3}
        />
      ) : (
        <EmptySection
          title={props.guess.title || (MODULE_LABELS.guess ?? module)}
          subtitle={props.guess.subtitle}
          card="grid"
        />
      );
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
    case 'continue':
      return <ContinueRow vods={props.continueWatching} />;
    default:
      return null;
  }
}

/** 编辑精选（值得一看）：对应 Android EditorialRow（16:9 横滑宽卡 68% 屏宽，片名与单行简介压图底）。 */
function EditorialRow({
  title,
  subtitle,
  vods,
}: {
  title: string;
  subtitle?: string;
  vods: PreviewVod[];
}) {
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={title} subtitle={subtitle} />
      <div className="flex gap-2 overflow-hidden">
        {vods.slice(0, 3).map((v, i) => {
          const desc = v.blurb || v.year || '';
          return (
            <div
              key={`${v.id}-${i}`}
              className="relative aspect-video w-[68%] shrink-0 overflow-hidden rounded-card bg-tile2"
            >
              <PreviewCover src={v.slide || v.pic} id={v.id} />
              <div className="android-editorial-scrim pointer-events-none absolute inset-0" />
              <div className="absolute inset-x-2 bottom-1.5 z-10">
                <div className="truncate text-mini font-semibold text-onimage">{v.name}</div>
                {desc ? <div className="truncate text-kicker text-onimage/75">{desc}</div> : null}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

/** 快捷入口：每行 2 个 16:9 卡片，背景图 + 底部渐变 + 标题/副标题压在左下。 */
function LinkGrid({ links }: { links: PreviewLink[] }) {
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <div className="grid grid-cols-2 gap-1.5">
        {links.slice(0, 4).map((l, i) => (
          <div key={`${l.title}-${i}`} className="relative aspect-video overflow-hidden rounded-card bg-tile2">
            <PreviewCover src={l.pic} id={i} />
            <div className="android-editorial-scrim pointer-events-none absolute inset-0" />
            <div className="absolute inset-x-2 bottom-1.5 z-10">
              <span className="block truncate text-kicker font-semibold text-onimage">{l.title}</span>
              {l.subtitle ? <span className="block truncate text-kicker text-onimage/75">{l.subtitle}</span> : null}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

/** 横向滑动行：热度榜（0.66 + TOP 角标）/ 首页栏目（0.66）/ 专题与直播（1.4 横图）。 */
function ScrollRow({
  title,
  subtitle,
  vods,
  card,
  ranked,
  hint,
}: {
  title: string;
  subtitle?: string;
  vods: PreviewVod[];
  card: 'rank' | 'discover' | 'block';
  ranked?: boolean;
  hint?: string;
}) {
  const items = vods.slice(0, 4);
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={title} subtitle={subtitle} hint={hint} />
      <div className="flex gap-1.5 overflow-hidden">
        {items.map((v, i) => (
          <div
            key={`${v.id}-${i}`}
            className={`shrink-0 ${card === 'block' ? 'w-[25%]' : card === 'rank' ? 'w-[29%]' : 'w-[28%]'}`}
          >
            <div
              className={`relative overflow-hidden rounded-poster bg-tile2 ${
                card === 'discover' ? 'aspect-[1.4]' : 'aspect-[66/100]'
              }`}
            >
              <PreviewCover src={v.pic} id={v.id} />
              {ranked ? (
                <span className="absolute left-1 top-1 z-10 rounded-tiny bg-tomato px-1 text-kicker font-extrabold text-onimage">
                  TOP{i + 1}
                </span>
              ) : null}
            </div>
            <div className="mt-1 truncate text-mini font-semibold tracking-tight text-fg">{v.name}</div>
            {ranked && v.remarks ? <div className="truncate text-kicker text-fg3">{v.remarks}</div> : null}
          </div>
        ))}
      </div>
    </div>
  );
}

/** 海报网格：首页栏目（2/3 列）与猜你喜欢（3 列），片名都在海报下方。 */
function PosterGrid({
  title,
  subtitle,
  vods,
  columns,
}: {
  title: string;
  subtitle?: string;
  vods: PreviewVod[];
  columns: number;
}) {
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={title} subtitle={subtitle} />
      <div className={`grid gap-1.5 ${columns === 2 ? 'grid-cols-2' : 'grid-cols-3'}`}>
        {vods.slice(0, columns * 2).map((v, i) => (
          <div key={`${v.id}-${i}`}>
            <div className="relative aspect-[66/100] overflow-hidden rounded-poster bg-tile2">
              <PreviewCover src={v.pic} id={v.id} />
            </div>
            <div className="mt-1 truncate text-mini font-semibold tracking-tight text-fg">{v.name}</div>
          </div>
        ))}
      </div>
    </div>
  );
}

/** 继续观看：横滑 1.6 宽卡（横图优先）+ 底部进度条 + 片名与集数进度。 */
function ContinueRow({ vods }: { vods: PreviewVod[] }) {
  const percent = 42;
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title="继续观看" hint={vods.length === 0 ? '客户端按用户进度显示' : undefined} />
      <div className="flex items-start gap-1.5 overflow-hidden">
        {vods.length === 0
          ? [0, 1, 2].map((i) => (
              <div
                key={i}
                className="flex aspect-[16/10] w-[28%] shrink-0 items-center justify-center rounded-card border border-dashed border-line/60 bg-tile/30"
              >
                {i === 0 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
              </div>
            ))
          : vods.slice(0, 4).map((v, i) => (
              <div key={`${v.id}-${i}`} className="w-[28%] shrink-0">
                <div className="relative aspect-[16/10] overflow-hidden rounded-poster bg-tile2">
                  <PreviewCover src={v.slide || v.pic} id={v.id} />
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
