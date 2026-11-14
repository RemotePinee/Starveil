import type { ReactNode } from 'react';

/**
 * Bento 格子。外观与拍板稿一致：
 * 22px 圆角、无边框、hover 时背景从 tile 提到 tile2（不上浮、不加阴影）。
 * 列/行跨度由调用方用 grid 工具类决定，组件本身不管布局。
 */
type Tone = 'plain' | 'lime' | 'tomato';

const TONE: Record<Tone, string> = {
  plain: 'bg-tile text-fg hover:bg-tile2',
  lime: 'bg-lime text-ink',
  tomato: 'bg-tomato text-ink',
};

export function Tile({
  tone = 'plain',
  className = '',
  children,
}: {
  tone?: Tone;
  className?: string;
  children: ReactNode;
}) {
  return (
    <section
      className={`${TONE[tone]} flex min-h-0 flex-col overflow-hidden rounded-tile px-4 py-3 transition-colors duration-150 ease-sf ${className}`}
    >
      {children}
    </section>
  );
}

const DOT: Record<'lime' | 'tomato' | 'fg3', string> = {
  lime: 'bg-lime',
  tomato: 'bg-tomato',
  fg3: 'bg-fg3',
};

/** 格子左上角的小标签：等宽、大写、宽字距，前面带一个语义点。 */
export function Kicker({ children, dot }: { children: ReactNode; dot?: 'lime' | 'tomato' | 'fg3' }) {
  return (
    <div className="flex shrink-0 items-center gap-2 font-mono text-xs font-bold uppercase tracking-widest text-fg3">
      {children}
      {dot ? <i className={`h-1 w-1 rounded-pill ${DOT[dot]}`} aria-hidden /> : null}
    </div>
  );
}

/** 大数字：等宽数字 + 紧字距，单位用小号字并降低透明度。 */
export function BigNumber({
  value,
  unit,
  size = 'md',
  tone = 'plain',
}: {
  value: string;
  unit?: string;
  size?: 'sm' | 'md' | 'lg';
  tone?: 'plain' | 'danger';
}) {
  const sizeClass = size === 'lg' ? 'text-4xl' : size === 'md' ? 'text-2xl' : 'text-xl';
  const toneClass = tone === 'danger' ? 'text-tomato' : '';
  return (
    <div className={`font-sans font-bold tracking-tight tabular ${sizeClass} ${toneClass}`}>
      {value}
      {unit ? <em className="ml-1 align-super font-sans text-xs font-bold not-italic opacity-50">{unit}</em> : null}
    </div>
  );
}
