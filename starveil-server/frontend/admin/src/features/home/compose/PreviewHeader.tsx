import { PlatformSwitcher, type PreviewSurface } from '../PlatformSwitcher';

const LABEL: Record<PreviewSurface, string> = {
  android: 'Android',
  ios: 'iOS',
  web: 'Web',
};

const META: Record<PreviewSurface, string> = {
  android: '推荐位跟着顶部分类 Tab 走，轮播按分类配置',
  ios: '轮播铺满整屏，底栏固定为首页 / 短剧 / 搜索，不跟随后台 Dock，也没有直播',
  web: '没有分类 Tab，热度榜和猜你喜欢按全库取内容，轮播取首页轮播',
};

/** 预览区顶部：端切换药丸 + 一行元信息（端名 │ 该端渲染规则）。 */
export function PreviewHeader({
  surface,
  onChange,
}: {
  surface: PreviewSurface;
  onChange: (surface: PreviewSurface) => void;
}) {
  return (
    <div className="flex w-full flex-col items-center gap-1.5">
      {/* 切换器独占一行：说明文案长度随端变化，和控件挤一行会把整条控件来回推动 */}
      <PlatformSwitcher value={surface} onChange={onChange} />
      {/* 固定单行高度：文案再长也只截断，不顶动上下布局 */}
      <p className="flex h-5 w-full items-center justify-center gap-2 text-kicker text-fg3">
        <span className="shrink-0 font-semibold text-fg2">{LABEL[surface]}</span>
        <span aria-hidden className="h-3 w-px shrink-0 bg-line" />
        <span className="truncate">{META[surface]}</span>
      </p>
    </div>
  );
}
