import { useState } from 'react';
import { Link, useSearch } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, LockKey, User } from '@phosphor-icons/react';
import { ApiError } from '@/shared/api/client';
import { login, sessionKeys } from '@/shared/api/auth';
import type { UserInfo } from '@/shared/api/types';
import { QrLoginPanel } from './QrLoginPanel';

export function LoginPage() {
  const { redirect } = useSearch({ from: '/login' });
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<'password' | 'qr'>('password');
  const [userName, setUserName] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');

  const mutation = useMutation({
    mutationFn: () => login(userName.trim(), password),
    onSuccess: (data: UserInfo) => {
      queryClient.setQueryData(sessionKeys.me(), data);
      window.location.assign(redirect || '/');
    },
    onError: (err: unknown) => {
      setError(err instanceof ApiError ? err.message : '登录失败，请稍后重试');
    },
  });

  return (
    <main className="relative isolate grid min-h-dvh place-items-center overflow-hidden px-page py-20">
      <div className="absolute inset-0 -z-20 bg-gradient-to-br from-ink-700 via-ink-950 to-page" />
      <div className="auth-scrim absolute inset-0 -z-10" />
      <div className="w-full max-w-md rounded-card border border-ink-600/70 bg-ink-900/85 p-7 shadow-2xl backdrop-blur md:p-9">
        <Link to="/" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          回首页
        </Link>
        <h1 className="mt-6 text-2xl font-semibold tracking-tight text-ink-50">登录 Starveil</h1>
        <p className="mt-1.5 text-kicker text-ink-300">登录后同步收藏、历史与会员状态。</p>

        <div className="mt-6 grid grid-cols-2 gap-1 rounded-pill border border-ink-700 bg-ink-850 p-1">
          {([
            ['password', '账号登录'],
            ['qr', '扫码登录'],
          ] as const).map(([value, label]) => (
            <button
              key={value}
              type="button"
              onClick={() => setMode(value)}
              className={`rounded-pill py-2 text-kicker transition ${
                mode === value ? 'bg-aqua font-semibold text-void' : 'text-ink-300 hover:text-ink-50'
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        {mode === 'qr' ? <QrLoginPanel redirect={redirect} /> : null}

        {mode === 'password' ? (
        <form
          className="mt-7 space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            setError('');
            if (!userName.trim() || !password) {
              setError('请输入账号与密码');
              return;
            }
            mutation.mutate();
          }}
        >
          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">账号</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <User className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input
                value={userName}
                onChange={(event) => setUserName(event.target.value)}
                autoComplete="username"
                aria-label="账号"
                className="min-w-0 flex-1 bg-transparent py-3 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none"
                placeholder="用户名"
              />
            </span>
          </label>

          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">密码</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <LockKey className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoComplete="current-password"
                aria-label="密码"
                className="min-w-0 flex-1 bg-transparent py-3 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none"
                placeholder="密码"
              />
            </span>
          </label>

          {error ? <p className="rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}

          <button
            type="submit"
            disabled={mutation.isPending}
            className="w-full rounded-control bg-aqua py-3 text-body font-semibold text-void transition hover:bg-aqua-soft disabled:opacity-60"
          >
            {mutation.isPending ? '登录中…' : '登录'}
          </button>
        </form>
        ) : null}

        <div className="mt-5 flex items-center justify-between text-micro">
          <Link to="/register" className="text-aqua transition hover:text-aqua-soft">注册账号</Link>
          <Link to="/findpass" className="text-ink-300 transition hover:text-aqua">忘记密码</Link>
        </div>

        <p className="mt-4 text-center text-micro leading-5 text-ink-500">
          继续即表示同意站点服务条款。账号与密码只提交给同源接口，不写入本地存储。
        </p>
      </div>
    </main>
  );
}
