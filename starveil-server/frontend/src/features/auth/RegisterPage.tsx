import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, LockKey, User } from '@phosphor-icons/react';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { register } from './api';

export function RegisterPage() {
  const queryClient = useQueryClient();
  const [userName, setUserName] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');
  const mutation = useMutation({
    mutationFn: () => register(userName.trim(), password),
    onSuccess: (data) => {
      queryClient.setQueryData(sessionKeys.me(), data);
      window.location.assign('/me');
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '注册失败，请稍后重试'),
  });

  return (
    <main className="relative isolate grid min-h-dvh place-items-center overflow-hidden px-page py-20">
      <div className="absolute inset-0 -z-20 bg-gradient-to-br from-ink-700 via-ink-950 to-page" />
      <div className="auth-scrim absolute inset-0 -z-10" />
      <div className="w-full max-w-md rounded-card border border-ink-600/70 bg-ink-900/85 p-7 shadow-2xl backdrop-blur md:p-9">
        <Link to="/login" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          返回登录
        </Link>
        <h1 className="mt-6 text-2xl font-semibold tracking-tight text-ink-50">注册 Starveil</h1>
        <p className="mt-1.5 text-kicker text-ink-300">创建账号后自动登录。</p>

        <form
          className="mt-7 space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            setError('');
            if (userName.trim().length < 2) return setError('用户名至少 2 个字符');
            if (password.length < 6) return setError('密码至少 6 位');
            if (password !== confirm) return setError('两次输入的密码不一致');
            mutation.mutate();
          }}
        >
          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">用户名</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <User className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input value={userName} onChange={(event) => setUserName(event.target.value)} autoComplete="username" aria-label="用户名" className="min-w-0 flex-1 bg-transparent py-3 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none" placeholder="用户名" />
            </span>
          </label>
          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">密码</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <LockKey className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="new-password" aria-label="密码" className="min-w-0 flex-1 bg-transparent py-3 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none" placeholder="至少 6 位" />
            </span>
          </label>
          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">确认密码</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <LockKey className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input type="password" value={confirm} onChange={(event) => setConfirm(event.target.value)} autoComplete="new-password" aria-label="确认密码" className="min-w-0 flex-1 bg-transparent py-3 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none" placeholder="再输入一次" />
            </span>
          </label>
          {error ? <p className="rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}
          <button type="submit" disabled={mutation.isPending} className="w-full rounded-control bg-aqua py-3 text-body font-semibold text-void transition hover:bg-aqua-soft disabled:opacity-60">
            {mutation.isPending ? '注册中…' : '注册'}
          </button>
        </form>
        <p className="mt-5 text-center text-micro text-ink-500">
          已有账号？<Link to="/login" className="text-aqua">去登录</Link>
        </p>
      </div>
    </main>
  );
}
