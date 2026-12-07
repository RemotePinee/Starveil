import { MODULE_LABELS } from './preview-labels';

/**
 * 未配置内容时的 Android 手机预览模块占位。
 *
 * 形态必须与真实 Android 客户端卡片一致：
 * - editorial 编辑精选，16:9 横滑宽卡（宽 68% 屏宽，commit 02fb6f4）
 * - rank      热度榜，竖版海报 0.66（POSTER_RATIO）
 * - grid      猜你喜欢，3 列竖版 0.66
 * - discover  专题与直播，横图 1.4（DISCOVER_CARD_RATIO）
 * - block     首页栏目，竖版 0.66 横滑
 */
type EmptyCard = 'rank' | 'grid' | 'editorial' | 'discover' | 'block';

/** 各模块共用的标题行：左主标题 + 可选副标题/提示，右侧可选「更多」。 */
export function SectionTitle({
  title,
  subtitle,
  hint,
  more = true,
}: {
  title: string;
  subtitle?: string;
  hint?: string;
  more?: boolean;
}) {
  const sub = subtitle || hint;
  return (
    <div className="flex items-center justify-between gap-2 px-0.5">
      <div className="min-w-0 flex-1">
        <b className="block truncate text-mini font-bold tracking-tight text-fg">{title}</b>
        {sub ? <span className="block truncate text-kicker text-fg3">{sub}</span> : null}
      </div>
      {more ? <span className="shrink-0 text-kicker text-fg3">更多</span> : null}
    </div>
  );
}

export function EmptySection({
  title,
  subtitle,
  card,
  hint = '还没有配置影片',
}: {
  title: string;
  subtitle?: string;
  card: EmptyCard;
  hint?: string;
}) {
  const frame =
    'flex items-center justify-center rounded-card border border-dashed border-line/60 bg-tile/30';

  if (card === 'editorial') {
    /* Android EditorialRow = 16:9 横滑宽卡，每张占 68% 屏宽，右侧露出下一张边缘 */
    return (
      <div className="flex shrink-0 flex-col gap-1.5">
        <SectionTitle title={title} subtitle={subtitle} hint={hint} />
        <div className="flex shrink-0 items-start gap-2 overflow-hidden">
          {[0, 1].map((i) => (
            <div key={i} className={`aspect-video w-[68%] shrink-0 ${frame}`}>
              {i === 0 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
            </div>
          ))}
        </div>
      </div>
    );
  }

  if (card === 'grid') {
    return (
      <div className="flex shrink-0 flex-col gap-1.5">
        <SectionTitle title={title} subtitle={subtitle} hint={hint} />
        <div className="grid shrink-0 grid-cols-3 gap-1.5">
          {[0, 1, 2].map((i) => (
            <div key={i} className={`aspect-[66/100] ${frame}`}>
              {i === 1 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
            </div>
          ))}
        </div>
      </div>
    );
  }

  const ratio = card === 'discover' ? 'aspect-[1.4]' : 'aspect-[66/100]';
  const width = card === 'block' ? 'w-[25%]' : card === 'rank' ? 'w-[29%]' : 'w-[28%]';

  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={title} subtitle={subtitle} hint={hint} />
      <div className="flex shrink-0 items-start gap-1.5 overflow-hidden">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className={`${ratio} ${width} shrink-0 ${frame}`}>
            {i === 0 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
          </div>
        ))}
      </div>
    </div>
  );
}

/** 快捷入口占位：2 列 16:9 横卡，形态与真实 HomeLinksRow 一致。 */
export function EmptyLinks() {
  return (
    <div className="flex shrink-0 flex-col gap-1.5">
      <SectionTitle title={MODULE_LABELS.links ?? '快捷入口'} hint="还没有配置入口" more={false} />
      <div className="grid shrink-0 grid-cols-2 gap-1.5">
        {[0, 1].map((i) => (
          <div
            key={i}
            className="flex aspect-video items-center justify-center rounded-card border border-dashed border-line/60 bg-tile/30"
          >
            {i === 0 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
          </div>
        ))}
      </div>
    </div>
  );
}

const POSTER_TONES = 5;

/** 预览封面：有图用图，加载失败自动收回，露出令牌渐变兜底。 */
export function PreviewCover({ src, id }: { src?: string; id: number }) {
  return (
    <>
      <div className="absolute inset-0" style={{ background: `var(--sf-poster-${(id % POSTER_TONES) + 1})` }} />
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

/** 复刻客户端首页 Starveil AI 图标（白色星幕箭头 + 珊瑚红顶翼 + 左上 AI 标），Android / iOS 预览共用。 */
export function StarveilAiGlyph({ className = 'size-7.5' }: { className?: string }) {
  return (
    <svg viewBox="0 0 34 34" className={className} aria-hidden>
      <rect x="5" y="6" width="10.5" height="6.5" rx="3.2" fill="var(--sf-on-image)" />
      <text
        x="10.2"
        y="10.8"
        textAnchor="middle"
        fontSize="5"
        fontWeight="800"
        fill="var(--sf-ios-oled)"
      >
        AI
      </text>
      <path d="M16.5 9.5 25.5 14.2 17.8 18.2Z" fill="var(--sf-ios-coral)" />
      <path
        d="M9.8 15.2 25.5 19.6 10.8 25.4c-1 .4-1.8-.6-1.3-1.5l2.5-4.3-2.9-2.8c-.7-.7-.1-1.9.7-1.6Z"
        fill="var(--sf-on-image)"
      />
    </svg>
  );
}

/** 轮播占位：全宽贴边 16:9，与真实 BannerPlaceholder 一致。 */
export function EmptyBanner() {
  return (
    <div className="flex aspect-video w-full shrink-0 items-center justify-center border-y border-dashed border-line/60 bg-tile/30">
      <span className="font-mono text-kicker tracking-widest text-fg3/50">轮播 · 待配置</span>
    </div>
  );
}
