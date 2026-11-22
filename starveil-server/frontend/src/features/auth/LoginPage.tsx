import { useEffect, useState } from 'react';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/shared/api/client';
import { useStartup } from '@/shared/api/config';
import { login, sessionKeys } from '@/shared/api/auth';
import type { UserInfo } from '@/shared/api/types';
import { FormField } from '@/shared/ui/FormField';
import { QrLoginPanel } from './QrLoginPanel';
import { AuthShell } from './AuthShell';

export function LoginPage() {
  const { redirect } = useSearch({ from: '/login' });
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const startup = useStartup();
  const modes = startup.data?.login_modes ?? ['device', 'password'];
  const hasKnownMode = modes.includes('device') || modes.includes('password');
  const passwordOn = !hasKnownMode || modes.includes('password');
  const qrOn = !hasKnownMode || modes.includes('device');
  const [mode, setMode] = useState<'password' | 'qr'>('password');
  const activeMode = !qrOn ? 'password' : !passwordOn ? 'qr' : mode;
  const [userName, setUserName] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (!startup.isSuccess) return;
    if (startup.data?.login_default === 'password' && passwordOn) {
      setMode('password');
      return;
    }
    if (qrOn) setMode('qr');
  }, [startup.isSuccess, startup.data?.login_default, passwordOn, qrOn]);

  const mutation = useMutation({
    mutationFn: () => login(userName.trim(), password),
    onSuccess: (data: UserInfo) => {
      queryClient.setQueryData(sessionKeys.me(), data);
      void navigate({ href: redirect || '/' });
    },
    onError: (err: unknown) => {
      setError(err instanceof ApiError ? err.message : '登录失败，请稍后重试');
    },
  });

  return (
    <AuthShell
      title="欢迎回来"
      lead="登录后同步收藏、观看进度与会员权益。"
      footer={
        <>
          没有 Starveil 账户？
          <Link to="/register" className="ml-1">
            立即注册 ↗
          </Link>
          <Link to="/findpass" className="ml-3">
            找回密码
          </Link>
        </>
      }
    >
      {passwordOn && qrOn ? (
        <div className="auth-mode-switch" role="tablist" aria-label="登录方式">
          <button
            type="button"
            role="tab"
            aria-selected={activeMode === 'password'}
            className={activeMode === 'password' ? 'is-active' : ''}
            onClick={() => setMode('password')}
          >
            密码登录
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeMode === 'qr'}
            className={activeMode === 'qr' ? 'is-active' : ''}
            onClick={() => setMode('qr')}
          >
            扫码登录
          </button>
        </div>
      ) : null}

      <div className="auth-mode-stage" key={activeMode}>
        {activeMode === 'qr' ? <QrLoginPanel redirect={redirect} /> : null}

        {activeMode === 'password' ? (
          <form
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
            <FormField
              label="账户名"
              tone="glass"
              value={userName}
              onChange={(event) => setUserName(event.target.value)}
              autoComplete="username"
              aria-label="账户名"
            />
            <FormField
              label="账户密码"
              tone="glass"
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              autoComplete="current-password"
              aria-label="账户密码"
            />

            {error ? <p className="mt-3 rounded-control bg-danger/15 px-3 py-2 text-kicker text-danger">{error}</p> : null}

            <button type="submit" disabled={mutation.isPending} className="auth-submit">
              {mutation.isPending ? '登录中…' : '登录'}
            </button>
          </form>
        ) : null}
      </div>
    </AuthShell>
  );
}
