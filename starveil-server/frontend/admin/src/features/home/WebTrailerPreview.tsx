import { useState } from 'react';

export type PreviewTrailerItem = {
  vod_id: number;
  vod_name: string;
  vod_year: string;
  type_name: string;
  backdrop: string;
  cutout: string;
};

export type PreviewTrailerConfig = {
  mode: 'plain' | 'matting';
  items: PreviewTrailerItem[];
};

/**
 * Web 预览中的「新片预告」模块：对齐真实 Web 端的透明主视觉 / 不透明全幅融幕剧场。
 * 读取与「新片预告」页相同的模式和已选片单，可在预览里直接点选缩略卡切换查看。
 */
export function WebTrailerPreview({ trailer }: { trailer?: PreviewTrailerConfig }) {
  const [active, setActive] = useState(0);
  const items = trailer?.items ?? [];
  const mode = trailer?.mode ?? 'plain';
  const safeIdx = items.length > 0 ? Math.min(active, items.length - 1) : 0;
  const current = items[safeIdx];

  if (items.length === 0) {
    return (
      <section className="mt-12 px-15">
        <div className="mb-4 flex items-baseline gap-4">
          <h2 className="text-2xl font-bold leading-8 text-onimage">新片预告</h2>
          <span className="text-mini text-onimage/45">
            {mode === 'matting' ? '透明主视觉模式 · 待勾选上首页预告片' : '不透明融幕模式 · 待勾选上首页预告片'}
          </span>
        </div>
        <div className="flex gap-8 rounded-card bg-tile/20 p-6">
          <div className="flex aspect-video w-[55%] items-center justify-center rounded-card bg-ink text-xs text-onimage/40">
            ▶ 在「内容 → 新片预告」勾选上首页片单后预览
          </div>
          <div className="flex flex-1 flex-col justify-end gap-4">
            <div className="flex-1 rounded-poster border border-dashed border-line/50" />
            <div className="flex gap-3">
              {[0, 1, 2, 3].map((i) => (
                <div key={i} className="aspect-[130/68] flex-1 rounded-poster bg-tile2/40" />
              ))}
            </div>
          </div>
        </div>
      </section>
    );
  }

  if (mode === 'matting') {
    const cutout = current?.cutout || '';
    const backdrop = current?.backdrop || '';
    return (
      <section className="relative mt-12 px-15">
        <div className="relative">
          {cutout ? (
            <>
              {backdrop ? (
                <div
                  className="pointer-events-none absolute -inset-12 z-0 bg-cover bg-center opacity-25 blur-3xl"
                  style={{ backgroundImage: `url(${backdrop})` }}
                  aria-hidden
                />
              ) : null}
              <img
                src={cutout}
                alt=""
                className="pointer-events-none absolute inset-y-0 right-0 z-0 h-full w-[45%] object-contain object-bottom opacity-90"
              />
            </>
          ) : backdrop ? (
            <div
              className="pointer-events-none absolute -inset-8 right-0 left-[40%] z-0 bg-cover bg-center opacity-35 blur-2xl"
              style={{ backgroundImage: `url(${backdrop})` }}
              aria-hidden
            />
          ) : null}

          <div className="relative z-10 flex flex-col gap-4">
            <h2 className="flex flex-wrap items-end gap-6 text-3xl font-semibold leading-none text-onimage">
              <span>新片预告</span>
              <span className="text-xl font-semibold text-onimage/90">
                {current?.vod_name}
                {current?.vod_year ? `（${current.vod_year}上映）` : ''}
              </span>
            </h2>

            <div className="flex items-stretch">
              <div className="relative aspect-video w-[54.86%] flex-none overflow-hidden rounded-card bg-ink ring-1 ring-inset ring-onimage/10">
                {backdrop ? <img src={backdrop} alt="" className="size-full object-cover opacity-90" /> : null}
                <div className="absolute inset-x-0 bottom-0 flex h-12 items-center gap-3 bg-gradient-to-t from-ink/90 to-transparent px-4 text-xs text-onimage">
                  <span>▶</span>
                  <div className="h-0.5 flex-1 rounded-pill bg-onimage/25">
                    <div className="h-full w-1/3 rounded-pill bg-onimage" />
                  </div>
                  <span>🔇</span>
                </div>
              </div>

              <div className="mx-10 flex min-w-0 flex-1 flex-col justify-end">
                <div className="flex justify-center gap-3 overflow-x-auto no-scrollbar py-1">
                  {items.map((item, idx) => {
                    const activeItem = idx === safeIdx;
                    return (
                      <button
                        key={item.vod_id}
                        type="button"
                        onClick={() => setActive(idx)}
                        className={`relative aspect-[130/68] w-24 flex-none overflow-hidden rounded-poster bg-ink transition ${
                          activeItem ? 'opacity-100 ring-2 ring-inset ring-onimage/90' : 'opacity-50 hover:opacity-80'
                        }`}
                      >
                        {item.backdrop ? <img src={item.backdrop} alt="" className="size-full object-cover" /> : null}
                      </button>
                    );
                  })}
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>
    );
  }

  // 不透明融幕模式：一体化深色影院舞台（左 55% 视频 + 右剧照自然左融 + 下方简介与单行横版缩略条）
  const art = current?.backdrop || '';
  return (
    <section className="mt-12 px-15">
      <div className="mb-3.5">
        <h2 className="text-2xl font-bold leading-8 text-onimage">新片预告</h2>
      </div>
      <div className="relative isolate flex items-end gap-7 overflow-hidden rounded-card bg-ink p-7">
        {art ? (
          <div
            className="pointer-events-none absolute inset-y-0 right-0 left-[30%] -z-10 bg-cover bg-center opacity-75"
            style={{ backgroundImage: `url(${art})` }}
            aria-hidden
          />
        ) : null}
        <div
          className="pointer-events-none absolute inset-0 -z-10 bg-gradient-to-r from-ink via-ink/85 to-ink/30"
          aria-hidden
        />

        <div className="relative aspect-video w-[55%] flex-none overflow-hidden rounded-poster bg-ink">
          {art ? <img src={art} alt="" className="size-full object-cover opacity-90" /> : null}
          <div className="absolute inset-x-0 bottom-0 flex h-11 items-center gap-3 bg-gradient-to-t from-ink/90 to-transparent px-4 text-xs text-onimage">
            <span>▶</span>
            <div className="h-0.5 flex-1 rounded-pill bg-onimage/25">
              <div className="h-full w-1/3 rounded-pill bg-lime" />
            </div>
            <span>🔇</span>
          </div>
        </div>

        <div className="flex min-w-0 flex-1 flex-col justify-end gap-4">
          <div className="min-w-0">
            <p className="truncate text-xs text-onimage/60">
              {[current?.vod_year, current?.type_name, '新片预告'].filter(Boolean).join(' · ')}
            </p>
            <h3 className="mt-1 truncate text-xl font-bold text-onimage">{current?.vod_name}</h3>
          </div>
          <div className="flex gap-2.5 overflow-x-auto no-scrollbar">
            {items.map((item, idx) => {
              const activeItem = idx === safeIdx;
              return (
                <button
                  key={item.vod_id}
                  type="button"
                  onClick={() => setActive(idx)}
                  className={`relative aspect-video w-28 flex-none overflow-hidden rounded-poster bg-ink transition ${
                    activeItem ? 'opacity-100 ring-2 ring-inset ring-onimage' : 'opacity-65 hover:opacity-95'
                  }`}
                >
                  {item.backdrop ? <img src={item.backdrop} alt="" className="size-full object-cover" /> : null}
                  <span className="absolute inset-x-0 bottom-0 truncate bg-gradient-to-t from-ink/90 to-transparent px-2 py-1 text-left text-micro font-medium text-onimage">
                    {item.vod_name}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      </div>
    </section>
  );
}
