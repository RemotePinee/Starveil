import { WarningCircle, FilmSlate, ArrowClockwise } from '@phosphor-icons/react';
import { buttonClass } from './Button';

export function RailSkeleton({ count = 6, landscape = false }: { count?: number; landscape?: boolean }) {
  return (
    <div className="flex gap-gutter overflow-hidden" aria-hidden>
      {Array.from({ length: count }, (_, index) => (
        <div key={index} className={landscape ? 'w-70 shrink-0' : 'w-poster-sm shrink-0 md:w-poster-lg'}>
          <div className={landscape ? 'aspect-video animate-pulse rounded-poster bg-raised' : 'aspect-2/3 animate-pulse rounded-poster bg-raised'} />
          <div className="mt-3 h-3 w-2/3 animate-pulse rounded-pill bg-raised" />
          <div className="mt-2 h-2.5 w-1/3 animate-pulse rounded-pill bg-raised" />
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

export function PosterGridSkeleton({ count = 12 }: { count?: number }) {
  return (
    <div
      className="grid grid-cols-2 gap-x-gutter gap-y-8 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5"
      aria-hidden
    >
      {Array.from({ length: count }, (_, index) => (
        <div key={index}>
          <div className="aspect-2/3 animate-pulse rounded-poster bg-raised" />
          <div className="mt-3 h-3 w-2/3 animate-pulse rounded-pill bg-raised" />
          <div className="mt-2 h-2.5 w-1/3 animate-pulse rounded-pill bg-raised" />
        </div>
      ))}
    </div>
  );
}

export function PageLoading() {
  return (
    <div className="page-shell screen-pad">
      <div className="h-3 w-24 animate-pulse rounded-pill bg-raised" />
      <div className="mt-5 h-12 w-72 max-w-full animate-pulse rounded-card bg-raised" />
      <div className="mt-5 h-3 w-96 max-w-full animate-pulse rounded-pill bg-raised" />
      <div className="mt-14">
        <RailSkeleton count={7} />
      </div>
    </div>
  );
}
