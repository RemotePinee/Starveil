import { ArrowLeft } from '@phosphor-icons/react';

export type ShortPlayNavSummary = {
  poster?: string;
  name?: string;
  meta?: string[];
  blurb?: string;
};

/**
 * 短剧展示页首帧骨架：复用真实三栏结构与卡片透传摘要，
 * 接口返回前直接铺出虚化背景、竖版海报与标题，数据到位后零跳动。
 */
export function ShortPlayDetailSkeleton({ state }: { state?: ShortPlayNavSummary }) {
  return (
    <main className="pb-20">
      <section className="sp-hero">
        <div className="sp-hero-backdrop" aria-hidden />
        {state?.poster ? <img src={state.poster} alt="" aria-hidden className="sp-hero-bg" /> : null}
        <div className="sp-hero-scrim" aria-hidden />

        <div className="page-shell">
          <span className="inline-flex items-center gap-1.5 rounded-pill bg-raised/70 px-3.5 py-1.5 text-micro text-secondary">
            <ArrowLeft className="size-3.5" aria-hidden />
            全部短剧
          </span>

          <div className="sp-hero-grid">
            <div className="sp-poster-frame">
              {state?.poster ? (
                <img src={state.poster} alt="" className="size-full object-cover" />
              ) : (
                <div className="sf-skeleton size-full" />
              )}
            </div>

            <div className="min-w-0">
              <p className="eyebrow text-accent">竖屏短剧</p>
              {state?.name ? (
                <h1 className="sp-title">{state.name}</h1>
              ) : (
                <div className="sf-skeleton mt-3 h-11 w-2/3 rounded-card" />
              )}
              <div className="mt-4 flex flex-wrap gap-2">
                {(state?.meta ?? []).length > 0 ? (
                  (state?.meta ?? []).map((chip) => (
                    <span key={chip} className="sp-meta-chip">
                      {chip}
                    </span>
                  ))
                ) : (
                  <>
                    <span className="sf-skeleton h-7 w-16 rounded-control" />
                    <span className="sf-skeleton h-7 w-20 rounded-control" />
                    <span className="sf-skeleton h-7 w-24 rounded-control" />
                  </>
                )}
              </div>
              {state?.blurb ? (
                <p className="mt-5 line-clamp-4 text-body leading-7 text-secondary">{state.blurb}</p>
              ) : (
                <div className="mt-6 space-y-2.5">
                  <div className="sf-skeleton h-3.5 w-full rounded-pill" />
                  <div className="sf-skeleton h-3.5 w-5/6 rounded-pill" />
                  <div className="sf-skeleton h-3.5 w-2/3 rounded-pill" />
                </div>
              )}
              <div className="mt-7 flex flex-wrap gap-2.5">
                <span className="sf-skeleton h-11 w-40 rounded-control" />
                <span className="sf-skeleton h-11 w-36 rounded-control" />
              </div>
            </div>

            <div className="sp-app-dock sf-skeleton-delay" aria-hidden>
              <div className="sp-dock-head">
                <span className="sf-skeleton h-4 w-24 rounded-pill" />
                <span className="sf-skeleton h-6 w-24 rounded-control" />
              </div>
              <div className="sp-qr-box sp-dock-qr is-empty p-0">
                <span className="sf-skeleton size-full rounded-card" />
              </div>
              <div className="sp-dock-copy space-y-2">
                <span className="sf-skeleton block h-3.5 w-3/4 rounded-pill" />
                <span className="sf-skeleton block h-3 w-full rounded-pill" />
              </div>
              <div className="sp-dock-actions">
                <span className="sf-skeleton h-8 w-24 rounded-control" />
                <span className="sf-skeleton h-8 w-20 rounded-control" />
              </div>
            </div>
          </div>
        </div>
      </section>

      <section className="page-shell mt-4 sf-skeleton-delay" aria-hidden>
        <div className="sp-ep-panel">
          <div className="flex items-center justify-between">
            <span className="sf-skeleton h-6 w-24 rounded-pill" />
            <span className="sf-skeleton h-4 w-16 rounded-pill" />
          </div>
          <div className="sp-ep-grid mt-5">
            {Array.from({ length: 20 }, (_, idx) => (
              <span
                key={idx}
                className="sf-skeleton block h-11 rounded-control"
                style={{ '--skel-i': idx % 10 } as React.CSSProperties}
              />
            ))}
          </div>
        </div>
      </section>
    </main>
  );
}
