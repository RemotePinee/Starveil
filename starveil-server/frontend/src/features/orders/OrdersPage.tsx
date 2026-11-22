import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { ArrowLeft, Receipt } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { useSession } from '@/shared/api/auth';
import { EmptyState, ErrorState, RailSkeleton } from '@/shared/ui/States';
import { PageHeader } from '@/shared/ui/PageHeader';
import { Pagination } from '@/shared/ui/Pagination';
import { buttonClass } from '@/shared/ui/Button';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import { fetchOrders } from './api';

const PAGE_SIZE = 20;

function statusLabel(status: string): { label: string; className: string } {
  if (status === 'paid') return { label: '已支付', className: 'bg-accent-soft text-accent' };
  if (status === 'refunded') return { label: '已退款', className: 'bg-gold/12 text-gold' };
  if (status === 'pending') return { label: '待支付', className: 'bg-overlay text-primary' };
  return { label: '已关闭', className: 'bg-raised text-tertiary' };
}

export function OrdersPage() {
  const [page, setPage] = useState(1);
  const session = useSession();
  const query = useQuery({
    queryKey: ['account', 'orders', page],
    queryFn: () => fetchOrders(page, PAGE_SIZE),
    enabled: Boolean(session.data),
    placeholderData: keepPreviousData,
    staleTime: 30 * 1000,
    retry: 1,
  });
  const totalPages = Math.max(1, Math.ceil((query.data?.total ?? 0) / PAGE_SIZE));
  const showLoading = useDelayedLoading(query.isLoading);

  return (
    <AuthGate title="登录后查看订单" hint="充值订单与支付状态都跟账号绑定。">
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <Link
            to="/me"
            className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            个人中心
          </Link>
          <PageHeader
            title="我的订单"
            lead="充值、会员与支付状态，都留在这里。"
            actions={
              <Link to="/me/vip" className={buttonClass('primary', 'md')}>
                开通会员
              </Link>
            }
          />

          <div className="mt-10">
            {query.isError ? <ErrorState message="订单加载失败" onRetry={() => void query.refetch()} /> : null}
            {showLoading ? <RailSkeleton count={3} /> : null}
            {query.data && query.data.list.length === 0 ? (
              <EmptyState title="还没有订单" hint="购买会员后，订单会出现在这里" />
            ) : null}
            {query.data && query.data.list.length > 0 ? (
              <>
                <div className="flex flex-col gap-2">
                  {query.data.list.map((row) => {
                    const state = statusLabel(row.status);
                    return (
                      <article key={row.order_no} className="flex flex-wrap items-center gap-4 rounded-card bg-surface p-5">
                        <span className="grid size-10 shrink-0 place-items-center rounded-pill bg-raised text-secondary">
                          <Receipt className="size-4" aria-hidden />
                        </span>
                        <div className="min-w-0 flex-1">
                          <p className="truncate font-mono text-kicker text-primary">{row.order_no}</p>
                          <p className="mt-1 text-micro text-tertiary">
                            {[row.plan, row.days ? `${row.days} 天` : '', row.created_at].filter(Boolean).join(' · ')}
                          </p>
                        </div>
                        <p className="font-display text-title text-primary">¥{row.amount.toFixed(2)}</p>
                        <span className={`rounded-pill px-2.5 py-1 text-micro ${state.className}`}>{state.label}</span>
                      </article>
                    );
                  })}
                </div>
                <Pagination page={page} totalPages={totalPages} onChange={setPage} />
              </>
            ) : null}
          </div>
        </div>
      </main>
    </AuthGate>
  );
}
