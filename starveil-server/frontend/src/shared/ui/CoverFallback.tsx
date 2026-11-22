import { FilmSlate } from '@phosphor-icons/react';

/**
 * 缺图时的封面占位：只保留一个克制的胶片图标，不显示片名首字或“暂无封面”文字。
 * 底色跟随明暗主题，图标走语义色。
 */
export function CoverFallback() {
  return (
    <div className="absolute inset-0 grid place-items-center overflow-hidden bg-[linear-gradient(155deg,var(--color-raised),var(--color-sunken))]">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_72%_18%,var(--color-accent-soft),transparent_58%)]"
      />
      <span className="relative grid size-11 place-items-center rounded-pill bg-surface/45 text-tertiary backdrop-blur-sm">
        <FilmSlate className="size-5" aria-hidden />
      </span>
    </div>
  );
}
