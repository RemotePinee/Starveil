import { Link, type ErrorComponentProps } from '@tanstack/react-router';
import { WarningCircle } from '@phosphor-icons/react';

export function NotFound() {
  return (
    <main className="mx-auto grid min-h-[60vh] w-full max-w-3xl place-items-center px-page pt-28 text-center">
      <div>
        <p className="text-kicker tracking-[0.2em] text-aqua">404</p>
        <h1 className="mt-3 text-3xl font-semibold text-ink-50">这页没有内容</h1>
        <p className="mt-2 text-kicker text-ink-300">链接可能过期，或者片单被下架了。</p>
        <Link to="/" className="mt-6 inline-flex rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void">
          回首页
        </Link>
      </div>
    </main>
  );
}

export function RouteError({ error, reset }: ErrorComponentProps) {
  const message = error instanceof Error ? error.message : '未知错误';
  return (
    <main className="mx-auto grid min-h-[60vh] w-full max-w-3xl place-items-center px-page pt-28 text-center">
      <div>
        <WarningCircle className="mx-auto size-9 text-coral" aria-hidden />
        <h1 className="mt-3 text-2xl font-semibold text-ink-50">页面加载失败</h1>
        <p className="mt-2 break-words text-kicker text-ink-300">{message}</p>
        <button
          type="button"
          onClick={reset}
          className="mt-6 rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void transition hover:bg-aqua-soft"
        >
          重试
        </button>
      </div>
    </main>
  );
}
