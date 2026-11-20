import { useEffect } from 'react';
import { FilmSlate, Lightning, ShieldCheck } from '@phosphor-icons/react';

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
  useEffect(() => {
    document.title = '关于 · Starveil';
  }, []);

  return (
    <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
      <p className="text-kicker tracking-[0.18em] text-aqua">ABOUT</p>
      <h1 className="mt-2 max-w-2xl text-3xl font-semibold leading-tight tracking-tight text-ink-50 md:text-5xl">
        一个把片单、剧集和播放放在同一张桌面上的影视站。
      </h1>
      <p className="mt-5 max-w-2xl text-body leading-7 text-ink-300">
        Starveil 的 Web 端与 Android 共用接口契约：首页编排、分类筛选、榜单与详情页由同一套后端提供。
        公开详情页由服务端渲染，站内导航保持 SPA 的响应速度。
      </p>

      <div className="mt-10 grid gap-gutter md:grid-cols-3">
        {CARDS.map((card) => (
          <section key={card.title} className="rounded-card border border-ink-700 bg-ink-900/50 p-6">
            <card.icon className="size-6 text-aqua" aria-hidden />
            <h2 className="mt-4 text-body font-semibold text-ink-50">{card.title}</h2>
            <p className="mt-2 text-kicker leading-6 text-ink-300">{card.body}</p>
          </section>
        ))}
      </div>
    </main>
  );
}
