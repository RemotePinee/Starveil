import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Check, Crown, Sparkle } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys, useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { useStartup } from '@/shared/api/config';
import { cn } from '@/shared/lib/cn';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import { safeExternalHref } from '@/shared/lib/format';
import type { MemberPlan, OrderCreate } from '@/shared/api/types';
import { PageHeader } from '@/shared/ui/PageHeader';
import { Chip } from '@/shared/ui/Chip';
import { buttonClass } from '@/shared/ui/Button';
import { EmptyState } from '@/shared/ui/States';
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

function PlanCard({ plan, selected, onSelect }: { plan: MemberPlan; selected: boolean; onSelect: () => void }) {
  return (
    <button
      type="button"
      onClick={onSelect}
      className={cn(
        'relative flex flex-col items-start rounded-panel p-6 text-left transition-colors duration-200',
        selected ? 'bg-accent-soft' : 'bg-surface hover:bg-raised',
      )}
    >
      <span className="flex w-full items-center justify-between gap-3">
        <span className="text-kicker text-secondary">{plan.title || plan.period}</span>
        {selected ? (
          <span className="grid size-5 place-items-center rounded-pill bg-accent text-on-accent">
            <Check weight="bold" className="size-3" aria-hidden />
          </span>
        ) : null}
      </span>
      <span className="mt-4 font-display text-display leading-none text-primary">{displayPrice(plan)}</span>
      <span className="mt-2 text-micro text-secondary">{plan.days} 天会员</span>
      {plan.points_price > 0 ? (
        <span className="mt-4 inline-flex items-center gap-1.5 rounded-pill bg-gold/12 px-2.5 py-1 text-micro text-gold">
          <Sparkle className="size-3" aria-hidden />
          {plan.points_price} 积分可兑
        </span>
      ) : null}
    </button>
  );
}

export function MembershipPage() {
  const session = useSession();
  const startup = useStartup();
  const queryClient = useQueryClient();
  const memberOn = startup.data?.member_enabled !== '0';
  const enabled = Boolean(session.data) && memberOn;
  const catalog = useQuery({ queryKey: ['member', 'catalog'], queryFn: fetchMemberCatalog, enabled, staleTime: 5 * 60 * 1000, retry: 1 });
  const channels = useQuery({ queryKey: ['member', 'channels'], queryFn: fetchPayChannels, enabled, staleTime: 5 * 60 * 1000, retry: 1 });
  const tip = useQuery({ queryKey: ['member', 'tip'], queryFn: fetchPayTip, enabled, staleTime: 10 * 60 * 1000, retry: 1 });
  const showCatalogLoading = useDelayedLoading(catalog.isLoading);
  const showChannelsLoading = useDelayedLoading(channels.isLoading);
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
  const tipUrl = safeExternalHref(tip.data?.url ?? '');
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

  if (!memberOn) {
    return (
      <AuthGate title="登录后开通会员" hint="会员权益与订单跟账号绑定。">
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
              title="会员中心"
              lead="会员体系已在后台关闭，当前不可开通或续费。"
            />
            <p className="mt-10 rounded-panel bg-surface p-6 text-body leading-7 text-secondary">
              已开通的会员权益不受影响；如需重新开放购买，请让运营在后台「会员体系」中启用。
            </p>
          </div>
        </main>
      </AuthGate>
    );
  }

  return (
    <AuthGate title="登录后开通会员" hint="会员权益与订单跟账号绑定。">
      <main className="screen-pad">
        <div className="page-shell">
          <Link
            to="/me"
            className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            个人中心
          </Link>
          <PageHeader
            title="会员中心"
            lead={
              session.data?.is_vip
                ? `当前：${session.data.group?.group_name || '会员'}。权益持续到会员到期。`
                : '开通会员，解锁完整剧集与高清播放。'
            }
            actions={
              <Link to="/me/orders" className={buttonClass('secondary', 'md')}>
                我的订单
              </Link>
            }
          />

          <section className="mt-[var(--spacing-section)]">
            <div className="flex items-baseline justify-between gap-4">
              <h2 className="display-title text-heading text-primary">选择套餐</h2>
              {catalog.data ? <span className="text-micro text-tertiary">共 {plans.length} 个套餐</span> : null}
            </div>
            {showCatalogLoading ? <div className="mt-5 h-40 animate-pulse rounded-panel bg-raised" /> : null}
            {catalog.isError ? (
              <p className="mt-5 text-kicker text-danger">
                价目表加载失败。
                <button type="button" onClick={() => void catalog.refetch()} className="ml-2 text-accent underline">
                  重试
                </button>
              </p>
            ) : null}
            {!catalog.isLoading && plans.length === 0 ? (
              <div className="mt-5">
                <EmptyState title="暂无可购买的套餐" hint="请稍后刷新" compact />
              </div>
            ) : null}
            <div className="mt-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {plans.map((plan) => (
                <PlanCard
                  key={plan.plan_id}
                  plan={plan}
                  selected={plan.plan_id === planId}
                  onSelect={() => setPlanId(plan.plan_id)}
                />
              ))}
            </div>
          </section>

          <section className="mt-[var(--spacing-section)] grid gap-6 lg:grid-cols-[1fr_380px]">
            <div className="rounded-panel bg-surface p-6 md:p-7">
              <h2 className="display-title text-title text-primary">支付方式</h2>
              {channelList.length === 0 ? (
                <p className="mt-3 text-kicker text-secondary">
                  {channels.isLoading
                    ? showChannelsLoading
                      ? '加载中…'
                      : ''
                    : channels.isError
                      ? '支付渠道加载失败，请刷新后重试。'
                      : '在线支付暂未开放，可使用卡密开通。'}
                </p>
              ) : (
                <div className="mt-4 flex flex-wrap gap-2">
                  {channelList.map((item) => (
                    <Chip key={item.code} active={channel === item.code} onClick={() => setChannel(item.code)}>
                      {item.name || item.code}
                    </Chip>
                  ))}
                </div>
              )}
              {tip.data?.hint || tipUrl ? (
                <div className="mt-5 flex flex-col gap-1.5 text-micro leading-5 text-tertiary">
                  {tip.data?.hint ? <p className="whitespace-pre-wrap break-words">{tip.data.hint}</p> : null}
                  {tipUrl ? (
                    <a
                      href={tipUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="max-w-full break-all text-accent underline underline-offset-4 transition-colors hover:text-primary"
                    >
                      查看链接
                    </a>
                  ) : null}
                </div>
              ) : null}
              <p className="mt-5 flex items-center gap-2 text-micro text-tertiary">
                <Crown className="size-3.5 text-gold" aria-hidden />
                支付与积分兑换由服务端结算；页面不缓存余额。
              </p>
            </div>

            <div className="rounded-panel bg-surface p-6 md:p-7">
              <p className="text-title font-semibold text-primary">结算</p>
              <p className="mt-4 font-display text-display leading-none text-primary">
                {selectedPlan ? displayPrice(selectedPlan) : '—'}
              </p>
              <p className="mt-2 text-micro text-tertiary">
                {selectedPlan ? `${selectedPlan.title || selectedPlan.period} · ${selectedPlan.days} 天` : '先选择一个套餐'}
              </p>
              <button
                type="button"
                disabled={!selectedPlan || !channel || order.isPending}
                onClick={() => {
                  setError('');
                  order.mutate();
                }}
                className={buttonClass('primary', 'lg', 'mt-6 w-full')}
              >
                {order.isPending ? '下单中…' : selectedPlan ? `去支付 ${displayPrice(selectedPlan)}` : '请选择套餐'}
              </button>
              {channel ? <p className="mt-3 text-center text-micro text-tertiary">支付渠道：{channel}</p> : null}
              {selectedPlan?.points_price ? (
                <button
                  type="button"
                  disabled={points.isPending}
                  onClick={() => {
                    setError('');
                    points.mutate(selectedPlan.plan_id);
                  }}
                  className={buttonClass('secondary', 'md', 'mt-2.5 w-full bg-gold/12 text-gold hover:bg-gold/20')}
                >
                  {points.isPending ? '兑换中…' : `${selectedPlan.points_price} 积分兑换`}
                </button>
              ) : null}

              {error ? <p className="mt-4 rounded-control bg-danger/10 px-3.5 py-2.5 text-kicker text-danger">{error}</p> : null}
              {notice ? <p className="mt-4 rounded-control bg-accent-soft px-3.5 py-2.5 text-kicker text-accent">{notice}</p> : null}

              {pending ? (
                <div className="mt-5 rounded-card bg-canvas p-4">
                  <p className="text-micro text-secondary">
                    订单 <span className="font-mono text-primary">{pending.order.order_code}</span>
                  </p>
                  <p className="mt-1 font-display text-title text-primary">{pending.order.order_price} 元</p>
                  <div className="mt-4 flex flex-col gap-2">
                    <a
                      href={payPageUrl(pending.payment, pending.order.order_code)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={buttonClass('primary', 'sm')}
                    >
                      前往支付
                    </a>
                    <button
                      type="button"
                      onClick={() => {
                        setError('');
                        check.mutate();
                      }}
                      disabled={check.isPending}
                      className={buttonClass('secondary', 'sm')}
                    >
                      {check.isPending ? '查询中…' : '我已完成支付'}
                    </button>
                  </div>
                </div>
              ) : null}
            </div>
          </section>
        </div>
      </main>
    </AuthGate>
  );
}
