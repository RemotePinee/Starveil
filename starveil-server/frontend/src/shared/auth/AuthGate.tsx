import type { ReactNode } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import { AuthError } from '@/shared/api/client';
import { useSession } from '@/shared/api/auth';
import { ErrorState } from '@/shared/ui/States';

export function AuthGate({ title, hint, children }: { title: string; hint: string; children: ReactNode }) {
  const session = useSession();
  const location = useLocation();

  if (session.isLoading) {
    return (
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <div className="h-40 animate-pulse rounded-card bg-ink-800" />
      </main>
    );
  }

  if (session.isError && !(session.error instanceof AuthError)) {
    return (
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <ErrorState message="账户信息加载失败" onRetry={() => void session.refetch()} />
      </main>
    );
  }

  if (!session.data) {
    return (
      <main className="mx-auto grid min-h-[60vh] w-full max-w-3xl place-items-center px-page pt-28 text-center">
        <div>
          <p className="text-kicker tracking-[0.18em] text-aqua">ACCOUNT</p>
          <h1 className="mt-2 text-3xl font-semibold text-ink-50">{title}</h1>
          <p className="mt-2 text-kicker text-ink-300">{hint}</p>
          <Link
            to="/login"
            search={{ redirect: location.pathname }}
            className="mt-6 inline-flex rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void transition hover:bg-aqua-soft"
          >
            去登录
          </Link>
        </div>
      </main>
    );
  }

  return <>{children}</>;
}
