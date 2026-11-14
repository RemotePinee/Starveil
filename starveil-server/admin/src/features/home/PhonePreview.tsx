/**
 * 手机预览：与客户端首页结构一一对应，不画假界面。
 *
 * 顺序固定：搜索胶囊 → 分类横排 → 16:9 轮播 → 带 TOP 角标的热榜
 * → 猜你喜欢三列 → dock（bottom_tab_icons 关闭时变矮、只剩文字）。
 */
export type PreviewVod = { id: number; name: string; pic?: string };
export type PreviewBanner = { id: number; title: string; pic: string };
export type PreviewLink = { title: string };

export type PhonePreviewProps = {
  dockIcons: boolean;
  banners: PreviewBanner[];
  hot: PreviewVod[];
  guess: PreviewVod[];
  links: PreviewLink[];
};

const CATEGORIES = ['推荐', '短剧', '电影', '剧集', '动漫'];

export function PhonePreview({ dockIcons, banners, hot, guess, links }: PhonePreviewProps) {
  const cover = banners[0];
  return (
    <div className="mx-auto w-full max-w-(--sf-phone-width) rounded-tile bg-canvas p-3">
      {/* 搜索胶囊 */}
      <div className="flex items-center gap-2 rounded-control bg-tile px-3 py-2 text-sm text-fg3">
        <span aria-hidden>⌕</span>
        <span>搜索你想看的</span>
      </div>

      {/* 分类横排 */}
      <div className="mt-2 flex gap-3 overflow-hidden text-sm">
        {CATEGORIES.map((c, i) => (
          <span key={c} className={i === 0 ? 'text-fg' : 'text-fg3'}>
            {c}
          </span>
        ))}
      </div>

      {/* 16:9 轮播 */}
      <div className="relative mt-2 aspect-video w-full overflow-hidden rounded-card">
        {cover?.pic ? (
          <img src={cover.pic} alt="" className="h-full w-full object-cover" />
        ) : (
          <div className="h-full w-full bg-tile2" />
        )}
        <span className="absolute bottom-2 left-2 rounded-chip bg-lime px-2 py-0.5 text-xs font-semibold text-ink">
          {cover?.title ?? '轮播位'}
        </span>
      </div>

      {/* 快捷入口 */}
      {links.length > 0 ? (
        <div className="mt-2 flex gap-2 overflow-hidden">
          {links.slice(0, 4).map((l) => (
            <span key={l.title} className="rounded-chip bg-tile px-2 py-1 text-xs text-fg2">
              {l.title}
            </span>
          ))}
        </div>
      ) : null}

      {/* 热榜：横向卡片 + TOP 角标 */}
      <div className="mt-3 flex gap-2 overflow-hidden">
        {hot.slice(0, 3).map((v, i) => (
          <div key={v.id} className="relative w-1/3 shrink-0">
            <div className="aspect-2/3 w-full overflow-hidden rounded-poster bg-tile2">
              {v.pic ? <img src={v.pic} alt="" className="h-full w-full object-cover" /> : null}
            </div>
            <span className="absolute left-1 top-1 rounded-chip bg-lime px-1 text-xs font-bold text-ink">
              {i + 1}
            </span>
            <p className="mt-1 truncate text-xs text-fg2">{v.name}</p>
          </div>
        ))}
      </div>

      {/* 猜你喜欢：三列 */}
      <div className="mt-3 grid grid-cols-3 gap-2">
        {guess.slice(0, 6).map((v) => (
          <div key={v.id}>
            <div className="aspect-2/3 w-full overflow-hidden rounded-poster bg-tile2">
              {v.pic ? <img src={v.pic} alt="" className="h-full w-full object-cover" /> : null}
            </div>
            <p className="mt-1 truncate text-xs text-fg3">{v.name}</p>
          </div>
        ))}
      </div>

      {/* dock */}
      <div className={`mt-3 flex items-center justify-around rounded-control bg-tile ${dockIcons ? 'py-2' : 'py-1'}`}>
        {['首页', '剧场', '会员', '我的'].map((tab, i) => (
          <span
            key={tab}
            className={`flex flex-col items-center gap-1 text-xs ${i === 0 ? 'text-lime' : 'text-fg3'}`}
          >
            {dockIcons ? <span aria-hidden className="h-4 w-4 rounded-chip bg-tile2" /> : null}
            {tab}
          </span>
        ))}
      </div>
    </div>
  );
}
