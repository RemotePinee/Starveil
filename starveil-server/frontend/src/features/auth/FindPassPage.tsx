import { useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import { ApiError } from '@/shared/api/client';
import { FormField } from '@/shared/ui/FormField';
import { AuthShell } from './AuthShell';
import { resetPassword, sendSms } from './api';

export function FindPassPage() {
  const navigate = useNavigate();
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
      void navigate({ href: '/me' });
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '重置失败，请稍后重试'),
  });

  return (
    <AuthShell
      title="找回密码"
      lead="通过注册手机号重置密码，验证码有效期以短信为准。"
      footer={
        <p>
          想起密码了？
          <Link to="/login" className="ml-1">
            返回登录
          </Link>
        </p>
      }
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          setError('');
          if (password.length < 8) return setError('密码至少 8 位');
          reset.mutate();
        }}
      >
        <FormField
          label="手机号"
          tone="glass"
          value={phone}
          onChange={(event) => setPhone(event.target.value)}
          aria-label="手机号"
          autoComplete="tel"
        />
        <FormField
          label="验证码"
          tone="glass"
          value={code}
          onChange={(event) => setCode(event.target.value)}
          aria-label="验证码"
          trailing={
            <button
              type="button"
              disabled={!phone.trim() || sms.isPending}
              onClick={() => {
                setError('');
                sms.mutate();
              }}
              className="shrink-0 rounded-control bg-primary/10 px-3 py-2 text-micro text-primary transition-colors enabled:hover:bg-primary/15 disabled:opacity-40"
            >
              {sms.isPending ? '发送中…' : '发送验证码'}
            </button>
          }
        />
        <FormField
          label="新密码"
          tone="glass"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          aria-label="新密码"
          autoComplete="new-password"
        />
        {error ? <p className="mt-3 rounded-control bg-danger/15 px-3 py-2 text-kicker text-danger">{error}</p> : null}
        {notice ? <p className="mt-3 rounded-control bg-primary/10 px-3 py-2 text-kicker text-primary">{notice}</p> : null}
        <button
          type="submit"
          disabled={reset.isPending || !phone.trim() || !code.trim() || password.length < 8}
          className="auth-submit"
        >
          {reset.isPending ? '重置中…' : '重置密码'}
        </button>
      </form>
    </AuthShell>
  );
}
