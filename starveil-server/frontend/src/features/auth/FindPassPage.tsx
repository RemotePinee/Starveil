import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import { ArrowLeft, LockKey, Phone } from '@phosphor-icons/react';
import { ApiError } from '@/shared/api/client';
import { resetPassword, sendSms } from './api';

export function FindPassPage() {
  const [phone, setPhone] = useState('');
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const sms = useMutation({
    mutationFn: () => sendSms('findpass', phone.trim()),
    onSuccess: () => setNotice('验证码已发送'),
    onError: (err) => setError(err instanceof ApiError ? err.message : '验证码发送失败'),
  });
  const reset = useMutation({
    mutationFn: () => resetPassword(phone.trim(), password, code.trim()),
    onSuccess: () => {
      window.location.assign('/me');
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '重置失败，请稍后重试'),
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
        <h1 className="mt-6 text-2xl font-semibold tracking-tight text-ink-50">找回密码</h1>
        <p className="mt-1.5 text-kicker text-ink-300">通过注册手机号重置密码。</p>

        <form className="mt-7 space-y-4" onSubmit={(event) => { event.preventDefault(); setError(''); reset.mutate(); }}>
          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">手机号</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <Phone className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input value={phone} onChange={(event) => setPhone(event.target.value)} aria-label="手机号" autoComplete="tel" className="min-w-0 flex-1 bg-transparent py-3 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none" placeholder="注册手机号" />
            </span>
          </label>
          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">验证码</span>
            <span className="flex items-center gap-2">
              <input value={code} onChange={(event) => setCode(event.target.value)} aria-label="验证码" className="min-w-0 flex-1 rounded-control border border-ink-600 bg-ink-850 px-3 py-3 text-body text-ink-50 placeholder:text-ink-500 focus:border-aqua focus:outline-none" placeholder="短信验证码" />
              <button type="button" disabled={!phone.trim() || sms.isPending} onClick={() => { setError(''); sms.mutate(); }} className="shrink-0 rounded-control border border-ink-600 px-3 py-3 text-kicker text-ink-100 disabled:opacity-40">
                {sms.isPending ? '发送中…' : '发送验证码'}
              </button>
            </span>
          </label>
          <label className="block">
            <span className="mb-1.5 block text-micro text-ink-300">新密码</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <LockKey className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input type="password" value={password} onChange={(event) => setPassword(event.target.value)} aria-label="新密码" autoComplete="new-password" className="min-w-0 flex-1 bg-transparent py-3 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none" placeholder="至少 6 位" />
            </span>
          </label>
          {error ? <p className="rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}
          {notice ? <p className="rounded-control bg-aqua/10 px-3 py-2 text-kicker text-aqua-soft">{notice}</p> : null}
          <button type="submit" disabled={reset.isPending || !phone.trim() || !code.trim() || password.length < 6} className="w-full rounded-control bg-aqua py-3 text-body font-semibold text-void disabled:opacity-60">
            {reset.isPending ? '重置中…' : '重置密码'}
          </button>
        </form>
      </div>
    </main>
  );
}
