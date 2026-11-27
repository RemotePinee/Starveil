import { MODULE_LABELS } from './preview-labels';

/**
 * 未配置内容时的模块占位。
 *
 * 从 PhonePreview.tsx 拆出来：这些是四种形态的纯展示组件，和地球/图表那种
 * 交互逻辑无关，留在页面文件里会把手机预览推到 450 行上限之上。
 *
 * 形态必须和真实卡片一致，否则占位会撒谎：
 * - rank      热度榜，竖版海报 0.66（客户端 POSTER_RATIO）
 * - editorial 编辑精选，竖版 0.72（EDITORIAL_RATIO）
 * - grid      猜你喜欢，3 列竖版
 * - discover  专题与直播，横图 1.4（DISCOVER_CARD_RATIO）—— 和竖版海报区分开
 *
 * 不用实心色块：一块灰矩形在预览里看起来像"图挂了"。虚线框明确表达"还没有内容"。
 */
type EmptyCard = 'rank' | 'grid' | 'editorial' | 'discover' | 'block';

/** 各模块共用的标题行：粗标题 + 灰色提示。 */
export function SectionTitle({ title, hint }: { title: string; hint?: string }) {
  return (
    <div className="flex items-baseline gap-2 px-0.5">
      <b className="text-mini font-bold tracking-tight text-fg">{title}</b>
      {hint ? <span className="truncate text-kicker text-fg3">{hint}</span> : null}
    </div>
  );
}

export function EmptySection({
  title,
  card,
  hint = '还没有配置影片',
}: {
  title: string;
  card: EmptyCard;
  hint?: string;
}) {
  const frame =
    'flex items-center justify-center rounded-card border border-dashed border-line/60 bg-tile/30';

  if (card === 'editorial') {
    /* 客户端 EditorialRow 是 Row + 2 列（EDITORIAL_COLUMNS = 2），不是横滑 */
    return (
      <>
        <SectionTitle title={title} hint={hint} />
        <div className="grid shrink-0 grid-cols-2 gap-1.5">
          {[0, 1].map((i) => (
            <div key={i} className={`aspect-[72/100] ${frame}`}>
              {i === 0 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
            </div>
          ))}
        </div>
      </>
    );
  }

  if (card === 'grid') {
    return (
      <>
        <SectionTitle title={title} hint={hint} />
        <div className="grid shrink-0 grid-cols-3 gap-1.5">
          {[0, 1, 2].map((i) => (
            <div key={i} className={`aspect-[66/100] ${frame}`}>
              {i === 1 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
            </div>
          ))}
        </div>
      </>
    );
  }

  // 横滑形态：rank 竖版 0.66 / editorial 竖版 0.72 / discover 横版 1.4
  const ratio = card === 'discover' ? 'aspect-[1.4]' : 'aspect-[66/100]';
  /* 宽度照抄客户端：热度榜 116dp/390=30%，专题与直播 96dp/390=25% */
  const width = card === 'block' ? 'w-[22%]' : card === 'rank' ? 'w-[30%]' : 'w-[25%]';

  return (
    <>
      <SectionTitle title={title} hint={hint} />
      {/*
       * items-start 必须给：flex 默认 align-items:stretch，会把带 aspect-ratio
       * 的子元素拉到父容器的（0）高度上，比例直接失效、整块塌成一条线。
       */}
      <div className="flex shrink-0 items-start gap-1.5 overflow-hidden">
        {[0, 1, 2].map((i) => (
          <div key={i} className={`${ratio} ${width} shrink-0 ${frame}`}>
            {i === 0 ? <span className="text-kicker text-fg3/50">待配置</span> : null}
          </div>
        ))}
      </div>
    </>
  );
}

/** 快捷入口占位：一格一格的图标位，形态和真实 LinkGrid 一致。 */
export function EmptyLinks() {
  return (
    <>
      <SectionTitle title={MODULE_LABELS.links ?? '快捷入口'} hint="还没有配置入口" />
      <div className="grid shrink-0 grid-cols-4 gap-1.5">
        {[0, 1, 2, 3].map((i) => (
          <div
            key={i}
            className="flex aspect-square items-center justify-center rounded-card border border-dashed border-line/60 bg-tile/30"
          />
        ))}
      </div>
    </>
  );
}

/** 轮播占位：高度与真实 banner 一致（aspect-video），同样用虚线框表达「未配置」。 */
export function EmptyBanner() {
  return (
    <div className="flex aspect-video w-full shrink-0 items-center justify-center rounded-card border border-dashed border-line/60 bg-tile/30">
      <span className="font-mono text-kicker tracking-widest text-fg3/50">轮播 · 待配置</span>
    </div>
  );
}
