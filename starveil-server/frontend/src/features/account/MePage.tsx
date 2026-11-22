import { useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import {
  Bell,
  ChatCircleText,
  Clock,
  Crown,
  Heart,
  Receipt,
  SignOut,
  Sparkle,
  Ticket,
  Wallet,
  ArrowUpRight,
} from '@phosphor-icons/react';
import { logout as requestLogout, useSession } from '@/shared/api/auth';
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
    <span className="relative grid size-16 shrink-0 place-items-center overflow-hidden rounded-full bg-raised text-title font-semibold text-primary">
      {name.slice(0, 1)}
      {src && !broken ? (
        <img src={src} alt="" onError={() => setBroken(true)} className="absolute inset-0 size-full object-cover" />
      ) : null}
    </span>
  );
}

const ACTIONS = [
  { to: '/me/favs', label: '我的收藏', hint: '想再看一遍的片', icon: Heart },
  { to: '/me/history', label: '观看历史', hint: '从上次的位置继续', icon: Clock },
  { to: '/me/messages', label: '消息', hint: '系统与运营通知', icon: Bell },
  { to: '/me/vip', label: '会员中心', hint: '权益与开通记录', icon: Crown },
  { to: '/me/points', label: '积分任务', hint: '做任务换积分', icon: Sparkle },
  { to: '/me/card', label: '卡密兑换', hint: '用卡密开通权益', icon: Ticket },
  { to: '/me/orders', label: '我的订单', hint: '充值与购买记录', icon: Receipt },
  { to: '/me/withdraw', label: '提现', hint: '收益与到账记录', icon: Wallet },
  { to: '/me/feedback', label: '留言反馈', hint: '告诉我们哪里不对', icon: ChatCircleText },
] as const;

export function MePage() {
  const session = useSession();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [loggingOut, setLoggingOut] = useState(false);
  const [logoutError, setLogoutError] = useState('');

  if (session.isLoading) {
    return (
      <main className="screen-pad">
        <div className="page-shell">
          <div className="h-40 animate-pulse rounded-card bg-raised" />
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
        <div className="page-shell-narrow">
          <div className="mx-auto max-w-xl rounded-panel bg-surface px-6 py-12 text-center">
            <h1 className="sf-section-title text-heading">登录后查看个人中心</h1>
            <p className="mt-2 text-body text-secondary">收藏、历史、积分与会员状态都跟账号绑定。</p>
            <Link
              to="/login"
              search={{ redirect: '/me' }}
              className="mt-6 inline-flex h-11 items-center rounded-full bg-primary px-6 text-body font-semibold text-canvas"
            >
              去登录
            </Link>
          </div>
        </div>
      </main>
    );
  }

  const user = session.data;
  const name = user.user_nick_name || user.user_name;
  const group = user.group?.group_name || (user.is_vip ? '会员' : '普通用户');

  const logout = async () => {
    if (loggingOut) return;
    setLoggingOut(true);
    setLogoutError('');
    try {
      await requestLogout();
    } catch {
      setLogoutError('退出失败，请检查网络后重试');
      return;
    } finally {
      setLoggingOut(false);
    }
    queryClient.clear();
    await navigate({ to: '/' });
  };

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <header className="relative flex flex-wrap items-center gap-5">
          <div
            aria-hidden
            className="pointer-events-none absolute -left-6 -top-20 -z-10 h-56 w-[52%] bg-[radial-gradient(ellipse_at_20%_50%,var(--color-accent-soft),transparent_70%)]"
          />
          <Avatar name={name} src={user.user_portrait_thumb || user.user_portrait} />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2.5">
              <h1 className="truncate text-heading font-bold leading-tight text-primary">{name}</h1>
              <span className="rounded-full bg-gold/12 px-2.5 py-1 text-micro text-gold">{group}</span>
              {user.is_vip ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-gold px-2.5 py-1 text-micro font-semibold text-cinema">
                  <Crown weight="fill" className="size-3" aria-hidden />
                  VIP
                </span>
              ) : null}
            </div>
            <p className="mt-1 text-micro text-tertiary">@{user.user_name}</p>
          </div>
          <button
            type="button"
            onClick={() => void logout()}
            disabled={loggingOut}
            className="inline-flex h-9 items-center gap-2 rounded-full bg-surface px-4 text-kicker text-secondary transition-colors hover:bg-raised hover:text-primary disabled:opacity-50"
          >
            <SignOut className="size-4" aria-hidden />
            {loggingOut ? '退出中…' : '退出登录'}
          </button>
        </header>
        {logoutError ? (
          <p role="alert" className="mt-4 rounded-control bg-danger/15 px-3 py-2 text-kicker text-danger">
            {logoutError}
          </p>
        ) : null}

        <section className="mt-10 flex flex-wrap gap-x-16 gap-y-6">
          <div>
            <p className="text-micro text-tertiary">积分</p>
            <p className="mt-1 text-heading font-bold leading-none text-primary">{user.points}</p>
          </div>
          <div>
            <p className="text-micro text-tertiary">金币</p>
            <p className="mt-1 text-heading font-bold leading-none text-primary">{user.user_gold || '0'}</p>
          </div>
          <div>
            <p className="text-micro text-tertiary">累计观看</p>
            <p className="mt-1 text-heading font-bold leading-none text-primary">{watchTime(user.view_seconds)}</p>
          </div>
        </section>

        <section className="mt-14">
          <div className="sf-section-head">
            <h2 className="sf-section-title">常用入口</h2>
          </div>
          <div className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {ACTIONS.map(({ to, label, hint, icon: Icon }) => (
              <Link
                key={to}
                to={to}
                className="group flex items-center gap-4 rounded-card bg-surface p-4 transition-colors duration-200 hover:bg-raised"
              >
                <span className="grid size-10 shrink-0 place-items-center rounded-full bg-canvas text-secondary">
                  <Icon className="size-5" aria-hidden />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block text-body font-medium text-primary">{label}</span>
                  <span className="mt-0.5 block truncate text-micro text-tertiary">{hint}</span>
                </span>
                <ArrowUpRight className="size-4 shrink-0 text-tertiary transition-colors group-hover:text-accent" aria-hidden />
              </Link>
            ))}
          </div>
        </section>
      </div>
    </main>
  );
}
