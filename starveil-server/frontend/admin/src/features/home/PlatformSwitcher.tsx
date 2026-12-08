/**
 * 预览端切换药丸：高亮块淡入淡出，不做位移动画。
 *
 * 为什么不用"滑块位移"：
 * 1. 等分网格里 `w-1/3` 的滑块与按钮实际宽度对不齐（按钮受文字宽度影响），位移百分比又是按
 *    滑块自身宽度算的，切到后两端会越滑越偏，看起来像"跳一下"；
 * 2. 位移用的 translate 工具类 / 内联 transform 在离屏标签页里会被节流，肉眼看到的就是瞬切。
 * 每颗按钮自带一层高亮、只做 opacity 过渡，没有几何计算，也就没有对齐问题。
 */
const SURFACES = [
  ['android', 'Android'],
  ['ios', 'iOS'],
  ['web', 'Web'],
] as const;

export type PreviewSurface = (typeof SURFACES)[number][0];

export function PlatformSwitcher({
  value,
  onChange,
}: {
  value: PreviewSurface;
  onChange: (surface: PreviewSurface) => void;
}) {
  return (
    <div className="flex rounded-pill bg-tile p-1" role="tablist" aria-label="预览端">
      {SURFACES.map(([key, label]) => {
        const active = value === key;
        return (
          <button
            key={key}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => onChange(key)}
            className={`relative rounded-pill px-3 py-1 text-kicker font-semibold transition-colors duration-200 ${
              active ? 'text-ink' : 'text-fg3 hover:text-fg'
            }`}
          >
            <span
              aria-hidden
              className={`pointer-events-none absolute inset-0 rounded-pill bg-lime transition-opacity duration-200 ease-out motion-reduce:transition-none ${
                active ? 'opacity-100' : 'opacity-0'
              }`}
            />
            <span className="relative">{label}</span>
          </button>
        );
      })}
    </div>
  );
}
