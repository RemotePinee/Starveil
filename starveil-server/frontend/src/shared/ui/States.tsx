import { WarningCircle, FilmSlate, ArrowClockwise } from '@phosphor-icons/react';
import { buttonClass } from './Button';

export function RailSkeleton({ count = 6, landscape = false }: { count?: number; landscape?: boolean }) {
  return (
    <div className="sf-skeleton-delay flex gap-gutter overflow-hidden" aria-hidden>
      {Array.from({ length: count }, (_, index) => (
        <div key={index} className={landscape ? 'w-70 shrink-0' : 'w-poster-sm shrink-0 md:w-poster-lg'}>
          <div className={landscape ? 'sf-skeleton aspect-video rounded-poster' : 'sf-skeleton aspect-2/3 rounded-poster'} />
          <div className="sf-skeleton mt-3 h-3 w-2/3 rounded-pill" />
          <div className="sf-skeleton mt-2 h-2.5 w-1/3 rounded-pill" />
        </div>
      ))}
    </div>
  );
}

type EmptyProps = {
  title: string;
  hint?: string;
  action?: React.ReactNode;
  compact?: boolean;
};

export function EmptyState({ title, hint, action, compact = false }: EmptyProps) {
  return (
    <div
      className={
        compact
          ? 'flex flex-col items-center justify-center rounded-card bg-surface px-page py-11 text-center'
          : 'relative flex flex-col items-center justify-center overflow-hidden rounded-panel bg-surface px-page py-20 text-center'
      }
    >
      {!compact ? (
        <div
          aria-hidden
          className="pointer-events-none absolute inset-x-0 top-0 h-40 bg-[radial-gradient(ellipse_at_50%_0%,var(--color-accent-soft),transparent_70%)]"
        />
      ) : null}
      <span className="relative grid size-14 place-items-center rounded-pill bg-raised text-tertiary">
        <FilmSlate className="size-6" aria-hidden />
      </span>
      <p className="relative mt-5 text-title font-medium text-primary">{title}</p>
      {hint ? <p className="relative mt-2 max-w-md text-body leading-6 text-secondary">{hint}</p> : null}
      {action ? <div className="relative mt-6">{action}</div> : null}
    </div>
  );
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="flex flex-col items-center justify-center rounded-panel bg-surface px-page py-20 text-center">
      <span className="grid size-14 place-items-center rounded-pill bg-danger/12 text-danger">
        <WarningCircle className="size-6" aria-hidden />
      </span>
      <p className="mt-5 text-title font-medium text-primary">{message}</p>
      {onRetry ? (
        <button type="button" onClick={onRetry} className={buttonClass('secondary', 'md', 'mt-6')}>
          <ArrowClockwise className="size-4" aria-hidden />
          重试
        </button>
      ) : null}
    </div>
  );
}

export function PosterGridSkeleton({ count = 21 }: { count?: number }) {
  return (
    <div className="sf-poster-grid sf-skeleton-delay" aria-hidden>
      {Array.from({ length: count }, (_, index) => (
        <div key={index}>
          <div className="sf-skeleton aspect-2/3 rounded-poster" />
          <div className="sf-skeleton mt-3 h-3.5 w-3/4 rounded-pill" />
        </div>
      ))}
    </div>
  );
}

export function RankSkeleton({ sections = 2, perSection = 14 }: { sections?: number; perSection?: number }) {
  return (
    <div className="sf-skeleton-delay" aria-hidden>
      {Array.from({ length: sections }, (_, sectionIndex) => (
        <section key={sectionIndex} className="sf-section">
          <div className="sf-section-head">
            <div className="sf-skeleton h-7 w-28 rounded-pill" />
            <div className="sf-skeleton h-3.5 w-10 rounded-pill" />
          </div>
          <div className="sf-poster-grid">
            {Array.from({ length: perSection }, (_, cardIndex) => (
              <div key={cardIndex}>
                <div className="sf-skeleton aspect-2/3 rounded-poster" />
                <div className="sf-skeleton mt-3 h-3.5 w-3/4 rounded-pill" />
              </div>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

export function PageLoading() {
  return (
    <div className="page-shell screen-pad">
      <div className="sf-skeleton h-3 w-24 rounded-pill" />
      <div className="sf-skeleton mt-5 h-12 w-72 max-w-full rounded-card" />
      <div className="sf-skeleton mt-5 h-3 w-96 max-w-full rounded-pill" />
      <div className="mt-14">
        <RailSkeleton count={7} />
      </div>
    </div>
  );
}
