import { useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { Bell, ChatCircleText, Clock, Coins, Crown, Heart, Receipt, SignOut, Sparkle, Ticket, Wallet } from '@phosphor-icons/react';
import { clearSession, useSession } from '@/shared/api/auth';
import { AuthError } from '@/shared/api/client';
import { ErrorState } from '@/shared/ui/States';

function watchTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0 分钟';
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (hours > 0) return `${hours} 小时 ${minutes} 分`;
  return `${Math.max(1, minutes)} 分钟`;
}

function Avatar({ name, src }: { name: string; src: string }) {
  const [broken, setBroken] = useState(false);
  return (
    <span className="relative grid size-16 shrink-0 place-items-center overflow-hidden rounded-pill bg-ink-700 text-xl font-semibold text-ink-100">
      {name.slice(0, 1)}
      {src && !broken ? (
        <img
          src={src}
          alt=""
          onError={() => setBroken(true)}
          className="absolute inset-0 size-full object-cover"
        />
      ) : null}
    </span>
  );
}

export function MePage() {
  const session = useSession();
  const queryClient = useQueryClient();
  const navigate = useNavigate();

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
          <h1 className="mt-2 text-3xl font-semibold text-ink-50">登录后查看个人中心</h1>
          <p className="mt-2 text-kicker text-ink-300">收藏、历史、积分与会员状态都跟账号绑定。</p>
          <Link
            to="/login"
            search={{ redirect: '/me' }}
            className="mt-6 inline-flex rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void transition hover:bg-aqua-soft"
          >
            去登录
          </Link>
        </div>
      </main>
    );
  }

  const user = session.data;
  const name = user.user_nick_name || user.user_name;
  const group = user.group?.group_name || (user.is_vip ? '会员' : '普通用户');

  const logout = () => {
    clearSession();
    queryClient.clear();
    void navigate({ to: '/' });
  };

  return (
    <main className="mx-auto w-full max-w-5xl px-page pb-20 pt-28">
      <p className="text-kicker tracking-[0.18em] text-aqua">ACCOUNT</p>
      <section className="mt-3 rounded-card border border-ink-700 bg-gradient-to-br from-ink-800 via-ink-900 to-void p-6 md:p-8">
        <div className="flex flex-wrap items-center gap-5">
          <Avatar name={name} src={user.user_portrait_thumb || user.user_portrait} />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="truncate text-2xl font-semibold text-ink-50">{name}</h1>
              <span className="rounded-pill bg-gold/15 px-2.5 py-1 text-micro font-medium text-gold">
                {group}
              </span>
              {user.is_vip ? (
                <span className="inline-flex items-center gap-1 rounded-pill bg-gold px-2.5 py-1 text-micro font-semibold text-void">
                  <Crown weight="fill" className="size-3" aria-hidden />
                  VIP
                </span>
              ) : null}
            </div>
            <p className="mt-1 text-kicker text-ink-300">@{user.user_name}</p>
          </div>
          <button
            type="button"
            onClick={logout}
            className="inline-flex items-center gap-2 rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-300 transition hover:border-coral hover:text-coral"
          >
            <SignOut className="size-4" aria-hidden />
            退出登录
          </button>
        </div>

        <div className="mt-8 grid gap-gutter sm:grid-cols-3">
          <div className="rounded-control border border-ink-700/70 bg-ink-950/40 p-4">
            <Coins className="size-5 text-aqua" aria-hidden />
            <p className="mt-3 text-2xl font-semibold text-ink-50">{user.points}</p>
            <p className="mt-1 text-micro text-ink-300">积分</p>
          </div>
          <div className="rounded-control border border-ink-700/70 bg-ink-950/40 p-4">
            <Crown className="size-5 text-gold" aria-hidden />
            <p className="mt-3 text-2xl font-semibold text-ink-50">{user.user_gold || '0'}</p>
            <p className="mt-1 text-micro text-ink-300">金币</p>
          </div>
          <div className="rounded-control border border-ink-700/70 bg-ink-950/40 p-4">
            <Clock className="size-5 text-aqua-soft" aria-hidden />
            <p className="mt-3 text-2xl font-semibold text-ink-50">{watchTime(user.view_seconds)}</p>
            <p className="mt-1 text-micro text-ink-300">累计观看</p>
          </div>
        </div>

        <div className="mt-6 grid gap-3 sm:grid-cols-2">
          <Link
            to="/me/favs"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <Heart className="size-5 text-coral" aria-hidden />
            <span className="text-body font-medium text-ink-50">我的收藏</span>
          </Link>
          <Link
            to="/me/history"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <Clock className="size-5 text-aqua" aria-hidden />
            <span className="text-body font-medium text-ink-50">观看历史</span>
          </Link>
          <Link
            to="/me/points"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <Sparkle className="size-5 text-aqua" aria-hidden />
            <span className="text-body font-medium text-ink-50">积分任务</span>
          </Link>
          <Link
            to="/me/vip"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-gold/60"
          >
            <Crown className="size-5 text-gold" aria-hidden />
            <span className="text-body font-medium text-ink-50">会员中心</span>
          </Link>
          <Link
            to="/me/orders"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <Receipt className="size-5 text-ink-100" aria-hidden />
            <span className="text-body font-medium text-ink-50">我的订单</span>
          </Link>
          <Link
            to="/me/card"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <Ticket className="size-5 text-aqua-soft" aria-hidden />
            <span className="text-body font-medium text-ink-50">卡密兑换</span>
          </Link>
          <Link
            to="/me/withdraw"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <Wallet className="size-5 text-gold" aria-hidden />
            <span className="text-body font-medium text-ink-50">提现</span>
          </Link>
          <Link
            to="/me/messages"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <Bell className="size-5 text-aqua" aria-hidden />
            <span className="text-body font-medium text-ink-50">消息</span>
          </Link>
          <Link
            to="/me/feedback"
            className="flex items-center gap-3 rounded-control border border-ink-700 bg-ink-950/40 p-4 transition hover:border-aqua/60"
          >
            <ChatCircleText className="size-5 text-ink-100" aria-hidden />
            <span className="text-body font-medium text-ink-50">留言反馈</span>
          </Link>
        </div>
      </section>
    </main>
  );
}
