import { useEffect, useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { useStartup } from '@/shared/api/config';
import { FormField } from '@/shared/ui/FormField';
import { AuthShell } from './AuthShell';
import { register, sendSms } from './api';

type Mode = 'account' | 'phone';

export function RegisterPage() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const startup = useStartup();
  const modes = startup.data?.register_modes ?? ['account'];
  const accountOn = modes.includes('account') || modes.length === 0;
  const phoneOn = modes.includes('phone');
  const [mode, setMode] = useState<Mode>(accountOn ? 'account' : 'phone');
  const [userName, setUserName] = useState('');
  const [phone, setPhone] = useState('');
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => {
    if (mode === 'account' && !accountOn && phoneOn) setMode('phone');
    if (mode === 'phone' && !phoneOn && accountOn) setMode('account');
  }, [accountOn, mode, phoneOn]);

  const sms = useMutation({
    mutationFn: () => sendSms('register', phone.trim()),
    onSuccess: () => {
      setNotice('验证码已发送');
      setError('');
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '验证码发送失败'),
  });

  const mutation = useMutation({
    mutationFn: () =>
      mode === 'phone'
        ? register(phone.trim(), password, code.trim())
        : register(userName.trim(), password),
    onSuccess: (data) => {
      queryClient.setQueryData(sessionKeys.me(), data);
      void navigate({ href: '/me' });
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '注册失败，请稍后重试'),
  });

  const submit = () => {
    setError('');
    setNotice('');
    if (mode === 'phone' && !/^1[3-9]\d{9}$/.test(phone.trim())) {
      setError('请输入有效的手机号');
      return;
    }
    if (mode === 'phone' && code.trim().length < 4) {
      setError('请输入短信验证码');
      return;
    }
    if (mode === 'account' && userName.trim().length < 2) {
      setError('用户名至少 2 个字符');
      return;
    }
    if (password.length < 8) {
      setError('密码至少 8 位');
      return;
    }
    if (password !== confirm) {
      setError('两次输入的密码不一致');
      return;
    }
    mutation.mutate();
  };

  return (
    <AuthShell
      title="创建账户"
      lead="注册后自动登录，收藏与进度从这一刻开始记录。"
      footer={
        <p>
          已有账户？
          <Link to="/login" className="ml-1">
            去登录
          </Link>
        </p>
      }
    >
      {accountOn && phoneOn ? (
        <div className="auth-mode-switch" role="tablist" aria-label="注册方式">
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'account'}
            className={mode === 'account' ? 'is-active' : ''}
            onClick={() => setMode('account')}
          >
            账号注册
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'phone'}
            className={mode === 'phone' ? 'is-active' : ''}
            onClick={() => setMode('phone')}
          >
            手机号注册
          </button>
        </div>
      ) : null}

      <form
        className="auth-mode-stage"
        key={mode}
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        {mode === 'phone' ? (
          <>
            <FormField
              label="手机号"
              tone="glass"
              value={phone}
              onChange={(event) => setPhone(event.target.value)}
              autoComplete="tel"
              inputMode="numeric"
              aria-label="手机号"
            />
            <div className="flex items-end gap-2">
              <div className="min-w-0 flex-1">
                <FormField
                  label="验证码"
                  tone="glass"
                  value={code}
                  onChange={(event) => setCode(event.target.value)}
                  autoComplete="one-time-code"
                  inputMode="numeric"
                  aria-label="验证码"
                />
              </div>
              <button
                type="button"
                disabled={sms.isPending || !/^1[3-9]\d{9}$/.test(phone.trim())}
                onClick={() => {
                  setError('');
                  sms.mutate();
                }}
                className="h-12 shrink-0 rounded-control bg-raised px-4 text-kicker text-primary transition-colors hover:bg-overlay disabled:opacity-40"
              >
                {sms.isPending ? '发送中…' : '发送验证码'}
              </button>
            </div>
          </>
        ) : (
          <FormField
            label="用户名"
            tone="glass"
            value={userName}
            onChange={(event) => setUserName(event.target.value)}
            autoComplete="username"
            aria-label="用户名"
          />
        )}

        <FormField
          label="密码"
          tone="glass"
          type="password"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          autoComplete="new-password"
          aria-label="密码"
        />
        <FormField
          label="确认密码"
          tone="glass"
          type="password"
          value={confirm}
          onChange={(event) => setConfirm(event.target.value)}
          autoComplete="new-password"
          aria-label="确认密码"
        />

        {notice ? <p className="mt-3 rounded-control bg-accent-soft px-3 py-2 text-kicker text-primary">{notice}</p> : null}
        {error ? <p className="mt-3 rounded-control bg-danger/15 px-3 py-2 text-kicker text-danger">{error}</p> : null}
        <button type="submit" disabled={mutation.isPending || (!accountOn && !phoneOn)} className="auth-submit">
          {mutation.isPending ? '注册中…' : '注册'}
        </button>
      </form>
    </AuthShell>
  );
}
