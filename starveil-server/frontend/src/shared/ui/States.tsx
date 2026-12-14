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

const TITLE_WIDTHS = ['w-4/5', 'w-2/3', 'w-3/4', 'w-3/5', 'w-5/6', 'w-7/12', 'w-11/12'] as const;

export function PosterGridSkeleton({ count = 21 }: { count?: number }) {
  return (
    <div className="sf-poster-grid sf-skeleton-delay" aria-hidden>
      {Array.from({ length: count }, (_, index) => {
        const delayStyle = { '--skel-i': index % 7 } as React.CSSProperties;
        return (
          <div key={index}>
            <div className="sf-skeleton aspect-2/3 rounded-poster" style={delayStyle} />
            <div
              className={`sf-skeleton mt-3 h-3.5 rounded-pill ${TITLE_WIDTHS[index % TITLE_WIDTHS.length]}`}
              style={delayStyle}
            />
          </div>
        );
      })}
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
          <div className="sf-poster-grid is-two-rows">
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

/** 播放页首帧骨架：按 16:9 舞台 + 工具栏 + 右侧选集栏的真实结构占位，消除进播前竖卡跳变。 */
export function WatchSkeleton() {
  return (
    <main className="bg-canvas pt-19" aria-hidden>
      <div className="watch-shell sf-skeleton-delay pb-20 pt-5">
        <div className="watch-stage">
          <div className="watch-player-card min-w-0">
            <div className="sf-skeleton aspect-video w-full" />
            <div className="watch-toolbar justify-between gap-4">
              <div className="flex items-center gap-3">
                <span className="sf-skeleton h-7 w-16 rounded-control" />
                <span className="sf-skeleton h-7 w-16 rounded-control" />
              </div>
              <div className="flex items-center gap-2">
                <span className="sf-skeleton h-8 w-28 rounded-control" />
                <span className="sf-skeleton h-8 w-14 rounded-control" />
              </div>
            </div>
          </div>

          <aside className="watch-side min-w-0 overflow-hidden">
            <div className="watch-side-dock p-5">
              <div className="flex items-center justify-between">
                <span className="sf-skeleton h-5 w-32 rounded-pill" />
                <span className="sf-skeleton h-5 w-12 rounded-pill" />
              </div>
              <div className="mt-4 flex gap-2">
                <span className="sf-skeleton h-8 w-20 rounded-control" />
                <span className="sf-skeleton h-8 w-20 rounded-control" />
              </div>
              <div className="mt-5 space-y-2.5">
                {Array.from({ length: 6 }, (_, idx) => (
                  <span
                    key={idx}
                    className="sf-skeleton block h-11 w-full rounded-control"
                    style={{ '--skel-i': idx } as React.CSSProperties}
                  />
                ))}
              </div>
            </div>
          </aside>
        </div>

        <div className="mt-8">
          <div className="sf-skeleton h-9 w-72 max-w-full rounded-card" />
          <div className="mt-4 flex flex-wrap gap-2.5">
            <span className="sf-skeleton h-5 w-14 rounded-pill" />
            <span className="sf-skeleton h-5 w-16 rounded-pill" />
            <span className="sf-skeleton h-5 w-20 rounded-pill" />
          </div>
          <div className="mt-4 space-y-2.5">
            <span className="sf-skeleton block h-3.5 w-full rounded-pill" />
            <span className="sf-skeleton block h-3.5 w-4/5 rounded-pill" />
          </div>
        </div>

        <div className="watch-inline mt-6">
          <div className="grid grid-cols-5 gap-2">
            {Array.from({ length: 10 }, (_, idx) => (
              <span key={idx} className="sf-skeleton watch-ep-card block" />
            ))}
          </div>
        </div>
      </div>
    </main>
  );
}
