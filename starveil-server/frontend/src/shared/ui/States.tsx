import { WarningCircle, MagnifyingGlass } from '@phosphor-icons/react';

export function RailSkeleton({ count = 6 }: { count?: number }) {
  return (
    <div className="flex gap-gutter overflow-hidden" aria-hidden>
      {Array.from({ length: count }, (_, index) => (
        <div key={index} className="w-poster-sm shrink-0 md:w-poster-lg">
          <div className="aspect-2/3 animate-pulse rounded-poster bg-ink-800" />
          <div className="mt-2 h-3 w-3/4 animate-pulse rounded-pill bg-ink-800" />
        </div>
      ))}
    </div>
  );
}

export function EmptyState({ title, hint }: { title: string; hint?: string }) {
  return (
    <div className="grid place-items-center rounded-card border border-ink-700 bg-ink-900/40 px-page py-16 text-center">
      <MagnifyingGlass className="size-8 text-ink-500" aria-hidden />
      <p className="mt-3 text-body font-medium text-ink-100">{title}</p>
      {hint ? <p className="mt-1 text-kicker text-ink-300">{hint}</p> : null}
    </div>
  );
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="grid place-items-center rounded-card border border-ink-700 bg-ink-900/40 px-page py-16 text-center">
      <WarningCircle className="size-8 text-coral" aria-hidden />
      <p className="mt-3 text-body font-medium text-ink-100">{message}</p>
      {onRetry ? (
        <button
          type="button"
          onClick={onRetry}
          className="mt-4 rounded-pill bg-ink-800 px-5 py-2 text-kicker text-ink-50 transition hover:bg-ink-600"
        >
          重试
        </button>
      ) : null}
    </div>
  );
}

export function PageLoading() {
  return (
    <div className="mx-auto w-full max-w-7xl px-page py-10">
      <div className="h-8 w-40 animate-pulse rounded-pill bg-ink-800" />
      <div className="mt-6">
        <RailSkeleton count={8} />
      </div>
    </div>
  );
}
