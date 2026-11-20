import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, Crown, Sparkle } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys, useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { cn } from '@/shared/lib/cn';
import type { MemberPlan, OrderCreate } from '@/shared/api/types';
import { createOrder, fetchMemberCatalog, fetchOrderStatus, fetchPayChannels, fetchPayTip, redeemPlan, vipPlans } from './api';
import { payPageUrl } from './card';

function displayPrice(plan: MemberPlan): string {
  return `¥${plan.price_yuan.toFixed(2)}`;
}

/** 服务端用「分」比对展示价，只接受 0-9 与最多两位小数，不能带 ¥。 */
function priceHint(plan: MemberPlan): string {
  return plan.price_yuan.toFixed(2);
}

function orderStatusLabel(code: number): string {
  if (code === 1) return '已支付';
  if (code === 2) return '已退款';
  if (code === 3) return '已关闭';
  return '待支付';
}

function PlanCard({
  plan,
  selected,
  onSelect,
}: {
  plan: MemberPlan;
  selected: boolean;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onSelect}
      className={cn(
        'relative flex flex-col items-start rounded-card border p-5 text-left transition',
        selected ? 'border-aqua bg-aqua/10' : 'border-ink-700 bg-ink-900/40 hover:border-ink-500',
      )}
    >
      {selected ? (
        <span className="absolute right-4 top-4 grid size-5 place-items-center rounded-pill bg-aqua text-void">
          <Check weight="bold" className="size-3" aria-hidden />
        </span>
      ) : null}
      <span className="text-kicker text-ink-300">{plan.title || plan.period}</span>
      <span className="mt-2 text-3xl font-semibold tracking-tight text-ink-50">{displayPrice(plan)}</span>
      <span className="mt-1 text-micro text-ink-300">{plan.days} 天会员</span>
      {plan.points_price > 0 ? (
        <span className="mt-3 inline-flex items-center gap-1 rounded-pill bg-gold/10 px-2.5 py-1 text-micro text-gold">
          <Sparkle className="size-3" aria-hidden />
          {plan.points_price} 积分可兑
        </span>
      ) : null}
    </button>
  );
}

export function MembershipPage() {
  const session = useSession();
  const queryClient = useQueryClient();
  const enabled = Boolean(session.data);
  const catalog = useQuery({ queryKey: ['member', 'catalog'], queryFn: fetchMemberCatalog, enabled, staleTime: 5 * 60 * 1000, retry: 1 });
  const channels = useQuery({ queryKey: ['member', 'channels'], queryFn: fetchPayChannels, enabled, staleTime: 5 * 60 * 1000, retry: 1 });
  const tip = useQuery({ queryKey: ['member', 'tip'], queryFn: fetchPayTip, enabled, staleTime: 10 * 60 * 1000, retry: 1 });
  const plans = vipPlans(catalog.data);
  const channelList = channels.data?.list ?? [];
  const [planId, setPlanId] = useState(0);
  const [channel, setChannel] = useState('');
  const [error, setError] = useState('');
  const [pending, setPending] = useState<{ order: OrderCreate; payment: string } | null>(null);
  const [notice, setNotice] = useState('');

  useEffect(() => {
    if (planId === 0 && plans[0]) setPlanId(plans[0].plan_id);
  }, [planId, plans]);

  useEffect(() => {
    if (!channel && channelList[0]) setChannel(channelList[0].code);
  }, [channel, channelList]);

  const selectedPlan = plans.find((plan) => plan.plan_id === planId) ?? null;
  const refreshAccount = () => {
    void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
    void queryClient.invalidateQueries({ queryKey: ['member', 'catalog'] });
  };

  const order = useMutation({
    mutationFn: () => {
      if (!selectedPlan || !channel) throw new Error('请选择套餐与支付方式');
      return createOrder(selectedPlan.plan_id, channel, priceHint(selectedPlan));
    },
    onSuccess: (data) => {
      setPending({ order: data, payment: channel });
      setNotice('');
      setError('');
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '下单失败，请稍后重试'),
  });

  const check = useMutation({
    mutationFn: () => {
      if (!pending) throw new Error('还没有待支付订单');
      return fetchOrderStatus(pending.order.order_code);
    },
    onSuccess: (data) => {
      setNotice(`订单状态：${orderStatusLabel(data.order_status)}`);
      if (data.order_status === 1) refreshAccount();
      // 只有待支付单还能继续付；已付/退款/关闭都把待支付区块收起。
      if (data.order_status !== 0) setPending(null);
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '查单失败，请稍后重试'),
  });

  const points = useMutation({
    mutationFn: (id: number) => redeemPlan(id),
    onSuccess: (data) => {
      setNotice(data.msg || '兑换成功');
      refreshAccount();
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '积分兑换失败'),
  });

  return (
    <AuthGate title="登录后开通会员" hint="会员权益与订单跟账号绑定。">
      <main className="mx-auto w-full max-w-6xl px-page pb-20 pt-28">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="text-kicker tracking-[0.18em] text-gold">MEMBERSHIP</p>
            <h1 className="mt-2 text-3xl font-semibold tracking-tight text-ink-50">会员中心</h1>
            <p className="mt-2 text-kicker text-ink-300">
              {session.data?.is_vip ? `当前：${session.data.group?.group_name || '会员'}` : '开通会员，解锁完整剧集与高清播放。'}
            </p>
          </div>
          <Link to="/me/orders" className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 transition hover:border-aqua">
            我的订单
          </Link>
        </div>

        <section className="mt-8">
          <h2 className="text-title font-semibold text-ink-50">选择套餐</h2>
          {catalog.isLoading ? <div className="mt-4 h-32 animate-pulse rounded-card bg-ink-800" /> : null}
          {catalog.isError ? (
            <p className="mt-4 text-kicker text-coral">
              价目表加载失败。
              <button type="button" onClick={() => void catalog.refetch()} className="ml-2 text-aqua underline">
                重试
              </button>
            </p>
          ) : null}
          {!catalog.isLoading && plans.length === 0 ? (
            <p className="mt-4 rounded-card border border-ink-700 bg-ink-900/40 p-5 text-kicker text-ink-300">
              暂无可购买的套餐，请稍后刷新。
            </p>
          ) : null}
          <div className="mt-4 grid gap-gutter sm:grid-cols-2 lg:grid-cols-3">
            {plans.map((plan) => (
              <PlanCard key={plan.plan_id} plan={plan} selected={plan.plan_id === planId} onSelect={() => setPlanId(plan.plan_id)} />
            ))}
          </div>
        </section>

        <section className="mt-8 rounded-card border border-ink-700 bg-ink-900/40 p-5">
          <h2 className="text-title font-semibold text-ink-50">支付方式</h2>
          {channelList.length === 0 ? (
            <p className="mt-3 text-kicker text-ink-300">
              {channels.isLoading
                ? '加载中…'
                : channels.isError
                  ? '支付渠道加载失败，请刷新后重试。'
                  : '在线支付暂未开放，可使用卡密开通。'}
            </p>
          ) : (
            <div className="mt-3 flex flex-wrap gap-2">
              {channelList.map((item) => (
                <button
                  key={item.code}
                  type="button"
                  onClick={() => setChannel(item.code)}
                  className={cn(
                    'rounded-pill border px-4 py-2 text-kicker transition',
                    channel === item.code ? 'border-aqua bg-aqua/10 text-aqua' : 'border-ink-600 text-ink-100 hover:border-ink-500',
                  )}
                >
                  {item.name || item.code}
                </button>
              ))}
            </div>
          )}

          <div className="mt-5 flex flex-wrap items-center gap-3">
            <button
              type="button"
              disabled={!selectedPlan || !channel || order.isPending}
              onClick={() => { setError(''); order.mutate(); }}
              className="rounded-pill bg-aqua px-6 py-3 text-body font-semibold text-void transition hover:bg-aqua-soft disabled:opacity-50"
            >
              {order.isPending ? '下单中…' : selectedPlan ? `去支付 ${displayPrice(selectedPlan)}` : '请选择套餐'}
            </button>
            {selectedPlan?.points_price ? (
              <button
                type="button"
                disabled={points.isPending}
                onClick={() => { setError(''); points.mutate(selectedPlan.plan_id); }}
                className="rounded-pill border border-gold/50 px-5 py-3 text-kicker text-gold transition hover:bg-gold/10 disabled:opacity-50"
              >
                {points.isPending ? '兑换中…' : `${selectedPlan.points_price} 积分兑换`}
              </button>
            ) : null}
          </div>

          {tip.data?.hint ? <p className="mt-4 text-micro leading-5 text-ink-300">{tip.data.hint}</p> : null}
          {error ? <p className="mt-3 rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}
          {notice ? <p className="mt-3 rounded-control bg-aqua/10 px-3 py-2 text-kicker text-aqua-soft">{notice}</p> : null}

          {pending ? (
            <div className="mt-5 rounded-control border border-ink-600 bg-ink-950/40 p-4">
              <p className="text-kicker text-ink-300">
                订单 <span className="text-ink-100">{pending.order.order_code}</span> · {pending.order.order_price} 元
              </p>
              <div className="mt-3 flex flex-wrap gap-2">
                <a
                  href={payPageUrl(pending.payment, pending.order.order_code)}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="rounded-pill bg-aqua px-4 py-2 text-kicker font-semibold text-void"
                >
                  前往支付
                </a>
                <button
                  type="button"
                  onClick={() => { setError(''); check.mutate(); }}
                  disabled={check.isPending}
                  className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 disabled:opacity-50"
                >
                  {check.isPending ? '查询中…' : '我已完成支付'}
                </button>
              </div>
            </div>
          ) : null}
        </section>

        <p className="mt-6 flex items-center gap-2 text-micro text-ink-500">
          <Crown className="size-3.5 text-gold" aria-hidden />
          支付与积分兑换由服务端结算；页面不缓存余额，成功后重新读取账户。
        </p>
      </main>
    </AuthGate>
  );
}
