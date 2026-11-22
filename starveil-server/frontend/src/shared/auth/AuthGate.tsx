import { useEffect, type ReactNode } from 'react';
import { Link, useLocation } from '@tanstack/react-router';
import { AuthError } from '@/shared/api/client';
import { clearQueryPersistence } from '@/shared/lib/queryPersistence';
import { useSession } from '@/shared/api/auth';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import { ErrorState } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';

export function AuthGate({ title, hint, children }: { title: string; hint: string; children: ReactNode }) {
  const session = useSession();
  const location = useLocation();
  const showSkeleton = useDelayedLoading(session.isLoading);

  useEffect(() => {
    if (session.error instanceof AuthError) clearQueryPersistence();
  }, [session.error]);

  if (session.isLoading) {
    if (!showSkeleton) return null;
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <div className="h-48 animate-pulse rounded-panel bg-raised" />
        </div>
      </main>
    );
  }

  if (session.isError && !(session.error instanceof AuthError)) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="账户信息加载失败" onRetry={() => void session.refetch()} />
        </div>
      </main>
    );
  }

  if (!session.data) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow relative isolate overflow-hidden rounded-panel bg-surface px-page py-24 text-center">
          <div
            aria-hidden
            className="absolute inset-x-0 top-0 -z-10 h-56 bg-[radial-gradient(ellipse_at_50%_0%,var(--color-accent-soft),transparent_70%)]"
          />
          <h1 className="display-title text-heading text-primary">{title}</h1>
          <p className="mt-3 text-body text-secondary">{hint}</p>
          <Link
            to="/login"
            search={{ redirect: location.pathname }}
            className={buttonClass('primary', 'lg', 'mt-8')}
          >
            去登录
          </Link>
        </div>
      </main>
    );
  }

  return <>{children}</>;
}
