import { useEffect, useState } from 'react';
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
import { clearQueryPersistence } from '@/app/queryPersistence';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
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
    <span className="relative grid size-20 shrink-0 place-items-center overflow-hidden rounded-full bg-raised text-heading font-semibold text-primary">
      {name.slice(0, 1)}
      {src && !broken ? (
        <img src={src} alt="" onError={() => setBroken(true)} className="absolute inset-0 size-full object-cover" />
      ) : null}
    </span>
  );
}

const ENTRY_GROUPS = [
  {
    title: '内容',
    items: [
      { to: '/me/favs', label: '我的收藏', hint: '想再看一遍的片', icon: Heart },
      { to: '/me/history', label: '观看历史', hint: '从上次的位置继续', icon: Clock },
    ],
  },
  {
    title: '权益',
    items: [
      { to: '/me/vip', label: '会员中心', hint: '权益与开通记录', icon: Crown },
      { to: '/me/points', label: '积分任务', hint: '做任务换积分', icon: Sparkle },
      { to: '/me/card', label: '卡密兑换', hint: '用卡密开通权益', icon: Ticket },
    ],
  },
  {
    title: '账户',
    items: [
      { to: '/me/messages', label: '消息', hint: '系统与运营通知', icon: Bell },
      { to: '/me/orders', label: '我的订单', hint: '充值与购买记录', icon: Receipt },
      { to: '/me/withdraw', label: '提现', hint: '收益与到账记录', icon: Wallet },
      { to: '/me/feedback', label: '留言反馈', hint: '告诉我们哪里不对', icon: ChatCircleText },
    ],
  },
] as const;

export function MePage() {
  const session = useSession();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [loggingOut, setLoggingOut] = useState(false);
  const [logoutError, setLogoutError] = useState('');
  const showSkeleton = useDelayedLoading(session.isLoading);

  useEffect(() => {
    if (session.error instanceof AuthError) clearQueryPersistence();
  }, [session.error]);

  if (session.isLoading) {
    if (!showSkeleton) return null;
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
  const stats = [
    { label: '积分', value: String(user.points) },
    { label: '金币', value: String(user.user_gold || '0') },
    { label: '累计观看', value: watchTime(user.view_seconds) },
  ] as const;
  const entryCount = ENTRY_GROUPS.reduce((total, section) => total + section.items.length, 0);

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
    clearQueryPersistence();
    await navigate({ to: '/' });
  };

  return (
    <main className="screen-pad">
      <div className="mx-auto w-full max-w-6xl">
        <div className="mb-5 flex flex-wrap items-end justify-between gap-4">
          <h1 className="text-heading font-semibold tracking-tight text-primary">个人中心</h1>
          <button
            type="button"
            onClick={() => void logout()}
            disabled={loggingOut}
            className="inline-flex h-9 items-center gap-2 rounded-control px-2 text-kicker text-tertiary transition-colors hover:bg-surface hover:text-primary disabled:opacity-50"
          >
            <SignOut className="size-4" aria-hidden />
            {loggingOut ? '退出中…' : '退出登录'}
          </button>
        </div>

        <header className="rounded-panel bg-surface px-6 py-6 md:px-8 md:py-7">
          <div className="flex flex-wrap items-center justify-between gap-8">
            <div className="flex min-w-0 items-center gap-5">
              <Avatar name={name} src={user.user_portrait_thumb || user.user_portrait} />
              <div className="min-w-0">
                <h2 className="truncate text-heading font-semibold tracking-tight text-primary">{name}</h2>
                <p className="mt-1.5 flex flex-wrap items-center gap-2 text-micro text-tertiary">
                  <span className="font-mono">@{user.user_name}</span>
                  <span aria-hidden>·</span>
                  {user.is_vip ? (
                    <span className="inline-flex items-center gap-1 font-medium text-gold">
                      <Crown weight="fill" className="size-3" aria-hidden />
                      VIP
                    </span>
                  ) : (
                    <span>{group}</span>
                  )}
                </p>
              </div>
            </div>

            <dl className="grid w-full grid-cols-3 gap-6 sm:w-auto sm:gap-12">
              {stats.map(({ label, value }) => (
                <div key={label}>
                  <dt className="text-micro text-tertiary">{label}</dt>
                  <dd className="mt-1.5 text-heading font-semibold leading-none tracking-tight text-primary tabular-nums">
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        </header>

        <section className="mt-16">
          <div className="flex items-end justify-between gap-4">
            <h2 className="text-title font-semibold tracking-tight text-primary">快捷入口</h2>
            <span className="text-micro text-tertiary">共 {entryCount} 个入口</span>
          </div>

          <div className="mt-5 grid items-stretch gap-4 md:grid-cols-3">
            {ENTRY_GROUPS.map((groupSection) => (
              <section key={groupSection.title} className="flex flex-col rounded-panel bg-surface p-5 md:p-6">
                <h3 className="text-body font-semibold text-primary">{groupSection.title}</h3>
                <div className="mt-4 flex flex-col">
                  {groupSection.items.map(({ to, label, hint, icon: Icon }) => (
                    <Link
                      key={to}
                      to={to}
                      className="group -mx-2 flex items-center gap-3 rounded-control px-2 py-2.5 transition-colors duration-200 hover:bg-raised"
                    >
                      <Icon
                        className="size-4 shrink-0 text-tertiary transition-colors group-hover:text-primary"
                        aria-hidden
                      />
                      <span className="min-w-0 flex-1">
                        <span className="block text-body font-medium text-primary">{label}</span>
                        <span className="mt-0.5 block truncate text-micro text-tertiary">{hint}</span>
                      </span>
                      <ArrowUpRight
                        className="size-3.5 shrink-0 text-tertiary opacity-0 transition-opacity group-hover:opacity-100"
                        aria-hidden
                      />
                    </Link>
                  ))}
                </div>
              </section>
            ))}
          </div>
        </section>

        {logoutError ? (
          <p role="alert" className="mt-6 rounded-control bg-danger/15 px-3 py-2 text-kicker text-danger">
            {logoutError}
          </p>
        ) : null}
      </div>
    </main>
  );
}
