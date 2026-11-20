import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { ArrowLeft, Receipt } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { useSession } from '@/shared/api/auth';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { fetchOrders } from './api';

const PAGE_SIZE = 20;

function statusLabel(status: string): { label: string; className: string } {
  if (status === 'paid') return { label: '已支付', className: 'bg-aqua/10 text-aqua' };
  if (status === 'refunded') return { label: '已退款', className: 'bg-gold/10 text-gold' };
  if (status === 'pending') return { label: '待支付', className: 'bg-ink-700 text-ink-100' };
  return { label: '已关闭', className: 'bg-ink-800 text-ink-300' };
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

  return (
    <AuthGate title="登录后查看订单" hint="充值订单与支付状态都跟账号绑定。">
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <div className="mt-3 flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="text-kicker tracking-[0.18em] text-aqua">ORDERS</p>
            <h1 className="mt-2 text-3xl font-semibold text-ink-50">我的订单</h1>
          </div>
          <Link to="/me/vip" className="rounded-pill bg-aqua px-4 py-2 text-kicker font-semibold text-void">
            开通会员
          </Link>
        </div>

        {query.isError ? (
          <div className="mt-8"><ErrorState message="订单加载失败" onRetry={() => void query.refetch()} /></div>
        ) : null}
        {query.data && query.data.list.length === 0 ? (
          <div className="mt-8"><EmptyState title="还没有订单" hint="购买会员后，订单会出现在这里" /></div>
        ) : null}

        {query.data && query.data.list.length > 0 ? (
          <>
            <div className="mt-7 flex flex-col gap-2">
              {query.data.list.map((row) => {
                const state = statusLabel(row.status);
                return (
                  <article key={row.order_no} className="flex flex-wrap items-center gap-4 rounded-card border border-ink-700 bg-ink-900/40 p-4">
                    <Receipt className="size-5 shrink-0 text-ink-300" aria-hidden />
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-mono text-kicker text-ink-100">{row.order_no}</p>
                      <p className="mt-1 text-micro text-ink-300">
                        {[row.plan, row.days ? `${row.days} 天` : '', row.created_at].filter(Boolean).join(' · ')}
                      </p>
                    </div>
                    <p className="text-body font-semibold text-ink-50">¥{row.amount.toFixed(2)}</p>
                    <span className={`rounded-pill px-2.5 py-1 text-micro ${state.className}`}>{state.label}</span>
                  </article>
                );
              })}
            </div>
            {totalPages > 1 ? (
              <nav className="mt-10 flex items-center justify-center gap-3" aria-label="分页">
                <button type="button" disabled={page <= 1} onClick={() => setPage(page - 1)} className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 disabled:opacity-40">上一页</button>
                <span className="text-kicker text-ink-300">{page} / {totalPages}</span>
                <button type="button" disabled={page >= totalPages} onClick={() => setPage(page + 1)} className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 disabled:opacity-40">下一页</button>
              </nav>
            ) : null}
          </>
        ) : null}
      </main>
    </AuthGate>
  );
}
