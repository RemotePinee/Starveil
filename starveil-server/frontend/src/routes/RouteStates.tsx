import { Link, type ErrorComponentProps } from '@tanstack/react-router';
import { WarningCircle } from '@phosphor-icons/react';
import { buttonClass } from '@/shared/ui/Button';

export function NotFound() {
  return (
    <main className="screen-pad">
      <div className="page-shell-narrow relative isolate overflow-hidden rounded-panel bg-surface px-page py-24 text-center">
        <div
          aria-hidden
          className="absolute inset-x-0 top-0 -z-10 h-56 bg-[radial-gradient(ellipse_at_50%_0%,var(--color-accent-soft),transparent_70%)]"
        />
        <p className="eyebrow text-accent">Error 404</p>
        <h1 className="display-title mt-4 text-display text-primary">这页没有内容</h1>
        <p className="mt-4 text-body text-secondary">链接可能过期，或者片单被下架了。</p>
        <Link to="/" className={buttonClass('primary', 'lg', 'mt-8')}>
          回首页
        </Link>
      </div>
    </main>
  );
}

export function RouteError({ error, reset }: ErrorComponentProps) {
  const message = error instanceof Error ? error.message : '未知错误';
  return (
    <main className="screen-pad">
      <div className="page-shell-narrow rounded-panel bg-surface px-page py-24 text-center">
        <span className="mx-auto grid size-14 place-items-center rounded-pill bg-danger/12 text-danger">
          <WarningCircle className="size-6" aria-hidden />
        </span>
        <h1 className="display-title mt-5 text-heading text-primary">页面加载失败</h1>
        <p className="mt-3 break-words text-body text-secondary">{message}</p>
        <button type="button" onClick={reset} className={buttonClass('primary', 'lg', 'mt-8')}>
          重试
        </button>
      </div>
    </main>
  );
}
