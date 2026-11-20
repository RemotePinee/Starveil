import { Link } from '@tanstack/react-router';
import { useSite } from '@/shared/api/config';

export function SiteFooter() {
  const site = useSite();
  const year = new Date().getFullYear();

  return (
    <footer className="border-t border-ink-700/60 bg-ink-950/40">
      <div className="mx-auto flex w-full max-w-7xl flex-col gap-6 px-page py-10 md:flex-row md:items-end md:justify-between">
        <div>
          <p className="text-kicker font-semibold tracking-[0.18em] text-ink-50">
            {(site.data?.name || 'STARVEIL').toUpperCase()}
          </p>
          <p className="mt-2 max-w-md text-micro leading-5 text-ink-300">
            {site.data?.description || '影视、短剧与直播，留一点时间给好内容。'}
          </p>
          <p className="mt-3 text-micro text-ink-500">
            © {year} {site.data?.name || 'Starveil'}
            {site.data?.icp ? ` · ${site.data.icp}` : ''}
          </p>
        </div>

        <nav className="flex flex-wrap gap-4 text-micro text-ink-300" aria-label="页脚导航">
          <Link to="/shortplay" className="transition hover:text-aqua">短剧</Link>
          <Link to="/topic" className="transition hover:text-aqua">专题</Link>
          <Link to="/live" className="transition hover:text-aqua">直播</Link>
          <Link to="/rank" className="transition hover:text-aqua">榜单</Link>
          <Link to="/terms" className="transition hover:text-aqua">条款</Link>
          <Link to="/about" className="transition hover:text-aqua">关于</Link>
          {site.data?.url ? (
            <a href={site.data.url} className="transition hover:text-aqua" rel="noopener noreferrer">
              站点首页
            </a>
          ) : null}
        </nav>
      </div>
    </footer>
  );
}
