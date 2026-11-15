/**
 * 手机预览：按客户端首页的真实结构与顺序渲染，视觉沿用拍板稿（Bento v3）。
 *
 * 语气与总览一致：kicker 用 mono 大写小字、标题用紧字距的粗体、
 * 海报没有图时用令牌里的渐变兜底（和总览"最近入库"同一套），
 * 而不是空白方块。
 */
export type PreviewVod = { id: number; name: string; pic?: string };
export type PreviewBanner = { id: number; title: string; pic: string };
export type PreviewLink = { title: string };
export type PreviewBlock = { id: number; title: string; layout: string; vods: PreviewVod[] };

export type PhonePreviewProps = {
  dockIcons: boolean;
  banners: PreviewBanner[];
  links: PreviewLink[];
  featured: PreviewVod[];
  blocks: PreviewBlock[];
  hot: PreviewVod[];
  guess: PreviewVod[];
  modules: string[];
};

const DEFAULT_MODULES = ['banner', 'featured', 'links', 'blocks', 'hot', 'guess'];
const CATEGORIES = ['推荐', '短剧', '电影', '剧集', '动漫'];
const POSTER_TONES = 5;

export function PhonePreview(props: PhonePreviewProps) {
  const order = props.modules.length > 0 ? props.modules : DEFAULT_MODULES;

  return (
    <div className="flex h-full max-h-full items-stretch justify-center">
      <div className="flex aspect-[9/16] max-h-full flex-col overflow-hidden rounded-phone bg-canvas">
        <div className="flex items-center justify-between px-4 pt-2 font-mono text-micro text-fg3">
          <span>9:41</span>
          <span className="tracking-widest">▮▮▮</span>
        </div>

        <div className="px-3 pt-1.5">
          <div className="flex h-7 items-center gap-1.5 rounded-pill bg-tile px-2.5 text-mini text-fg3">
            <span aria-hidden>⌕</span>
            <span>搜索你想看的</span>
          </div>
        </div>

        <div className="flex gap-2.5 px-3 pt-2 text-mini">
          {CATEGORIES.map((c, i) => (
            <span key={c} className={i === 0 ? 'font-semibold text-fg' : 'text-fg3'}>
              {c}
            </span>
          ))}
        </div>

        <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden px-3 pt-2">
          {order.map((module, index) => (
            <Section key={`${module}-${index}`} module={module} {...props} />
          ))}
        </div>

        <div
          className={`mx-3 mb-2 flex items-center justify-around rounded-control bg-tile ${
            props.dockIcons ? 'py-1.5' : 'py-1'
          }`}
        >
          {['首页', '剧场', '会员', '我的'].map((tab, i) => (
            <span
              key={tab}
              className={`flex flex-col items-center gap-0.5 text-micro ${i === 0 ? 'text-lime' : 'text-fg3'}`}
            >
              {props.dockIcons ? <span aria-hidden className="h-3 w-3 rounded-tiny bg-tile2" /> : null}
              {tab}
            </span>
          ))}
        </div>
      </div>
    </div>
  );
}

function Section({ module, ...props }: { module: string } & PhonePreviewProps) {
  switch (module) {
    case 'banner':
      return props.banners[0] ? <BannerHero banner={props.banners[0]} /> : null;
    case 'featured':
      return props.featured.length > 0 ? <Row title="编辑精选" vods={props.featured} action="更多" /> : null;
    case 'links':
      return props.links.length > 0 ? <Links links={props.links} /> : null;
    case 'blocks':
      return (
        <>
          {props.blocks.map((b) => (
            <Row key={b.id} title={b.title} vods={b.vods} grid={b.layout === 'grid'} />
          ))}
        </>
      );
    case 'hot':
      return props.hot.length > 0 ? <Row title="热度榜" vods={props.hot} ranked /> : null;
    case 'guess':
      return props.guess.length > 0 ? <Row title="猜你喜欢" vods={props.guess} grid /> : null;
    default:
      return null;
  }
}

function BannerHero({ banner }: { banner: PreviewBanner }) {
  return (
    <div className="relative aspect-video w-full overflow-hidden rounded-card bg-tile2">
      {banner.pic ? <img src={banner.pic} alt="" className="h-full w-full object-cover" /> : null}
      <div className="absolute inset-0 bg-gradient-to-t from-ink/70 to-transparent" />
      <span className="absolute inset-x-2 bottom-1.5 z-10 truncate text-micro font-semibold text-white">
        {banner.title || '轮播图'}
      </span>
    </div>
  );
}

function Links({ links }: { links: PreviewLink[] }) {
  return (
    <div className="flex gap-1.5 overflow-hidden">
      {links.slice(0, 4).map((l) => (
        <span key={l.title} className="truncate rounded-pill bg-tile px-2 py-1 text-micro text-fg2">
          {l.title}
        </span>
      ))}
    </div>
  );
}

/** 标题 + 三列海报；缺图时用令牌渐变兜底，和总览的海报墙同一套观感。 */
function Row({
  title,
  vods,
  ranked,
  grid,
  action,
}: {
  title: string;
  vods: PreviewVod[];
  ranked?: boolean;
  grid?: boolean;
  action?: string;
}) {
  const items = vods.slice(0, grid ? 6 : 3);
  return (
    <section className="flex shrink-0 flex-col gap-1.5">
      <div className="flex items-baseline gap-2">
        <h3 className="truncate text-mini font-bold tracking-tight text-fg">{title}</h3>
        {action ? <span className="text-micro text-fg3">{action}</span> : null}
      </div>
      <div className="grid grid-cols-3 gap-1.5">
        {items.map((v, i) => (
          <div key={`${v.id}-${i}`} className="relative">
            <div
              className="relative aspect-[2/3] w-full overflow-hidden rounded-poster"
              style={{ background: `var(--sf-poster-${(v.id % POSTER_TONES) + 1})` }}
            >
              {v.pic ? <img src={v.pic} alt="" className="h-full w-full object-cover" /> : null}
              {ranked ? (
                <span className="absolute left-1 top-1 z-10 rounded-pill bg-lime px-1 text-micro font-bold text-ink">
                  {i + 1}
                </span>
              ) : null}
              <div className="absolute inset-0 bg-gradient-to-t from-ink/70 via-transparent to-transparent" />
              <span className="absolute inset-x-1 bottom-1 z-10 truncate text-micro font-semibold text-white">
                {v.name}
              </span>
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}
