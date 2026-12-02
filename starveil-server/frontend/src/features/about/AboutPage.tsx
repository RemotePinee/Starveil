import { useEffect } from 'react';
import { FilmSlate, Lightning, ShieldCheck } from '@phosphor-icons/react';
import { useSiteName } from '@/shared/api/config';

const CARDS = [
  {
    icon: FilmSlate,
    title: '内容优先',
    body: '海报、剧集与播放进度按同一套数据口径呈现，不在前端拼假数据。',
  },
  {
    icon: Lightning,
    title: '轻量首屏',
    body: '路由级分包、海报懒加载；首屏只加载当前页面需要的代码。',
  },
  {
    icon: ShieldCheck,
    title: '同源安全',
    body: '接口与页面同域，登录态走 Cookie；不把令牌写进 localStorage。',
  },
] as const;

export function AboutPage() {
  const siteName = useSiteName();

  useEffect(() => {
    document.title = `关于 · ${siteName}`;
  }, [siteName]);

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <section className="relative isolate overflow-hidden rounded-panel bg-surface px-6 py-16 md:px-12 md:py-24">
          <div
            aria-hidden
            className="absolute inset-0 -z-10 bg-[radial-gradient(ellipse_at_78%_12%,var(--color-accent-soft),transparent_50%),linear-gradient(150deg,var(--color-raised),var(--color-surface)_62%)]"
          />
          <span
            aria-hidden
            className="absolute -right-6 top-0 -z-10 font-display text-[26vw] leading-none text-primary/4"
          >
            S
          </span>
          <h1 className="display-title max-w-4xl text-display text-primary">
            一个把片单、剧集和播放放在同一张桌面上的影视站。
          </h1>
          <p className="mt-7 max-w-2xl text-body leading-7 text-secondary">
            {siteName} 的 Web 端与 Android 共用接口契约：首页编排、分类筛选、榜单与详情页由同一套后端提供。
            公开详情页由服务端渲染，站内导航保持 SPA 的响应速度。
          </p>
        </section>

        <div className="mt-4 grid gap-3 md:grid-cols-3">
          {CARDS.map((card, index) => (
            <section key={card.title} className="rounded-panel bg-surface p-7">
              <div className="flex items-center justify-between">
                <span className="grid size-11 place-items-center rounded-pill bg-raised text-accent">
                  <card.icon className="size-5" aria-hidden />
                </span>
                <span className="font-mono text-micro text-tertiary">{String(index + 1).padStart(2, '0')}</span>
              </div>
              <h2 className="display-title mt-6 text-title text-primary">{card.title}</h2>
              <p className="mt-2 text-body leading-6 text-secondary">{card.body}</p>
            </section>
          ))}
        </div>
      </div>
    </main>
  );
}
