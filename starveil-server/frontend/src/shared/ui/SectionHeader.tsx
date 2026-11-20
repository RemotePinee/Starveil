import { Link } from '@tanstack/react-router';
import { ArrowRight } from '@phosphor-icons/react';

type Props = {
  title: string;
  subtitle?: string;
  to?: '/' | '/search' | '/rank' | '/filter';
  linkLabel?: string;
};

export function SectionHeader({ title, subtitle, to, linkLabel = '查看全部' }: Props) {
  return (
    <div className="mb-4 flex items-end justify-between gap-4">
      <div className="min-w-0">
        <h2 className="text-title font-semibold tracking-tight text-ink-50">{title}</h2>
        {subtitle ? <p className="mt-1 line-clamp-1 text-kicker text-ink-300">{subtitle}</p> : null}
      </div>
      {to ? (
        <Link
          to={to}
          className="group inline-flex shrink-0 items-center gap-1 text-kicker text-ink-300 transition hover:text-aqua"
        >
          {linkLabel}
          <ArrowRight className="size-3.5 transition group-hover:translate-x-0.5" aria-hidden />
        </Link>
      ) : null}
    </div>
  );
}
