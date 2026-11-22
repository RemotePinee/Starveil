import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { FormField } from '@/shared/ui/FormField';
import { AuthShell } from './AuthShell';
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
      <form
        onSubmit={(event) => {
          event.preventDefault();
          setError('');
          if (userName.trim().length < 2) return setError('用户名至少 2 个字符');
          if (password.length < 8) return setError('密码至少 8 位');
          if (password !== confirm) return setError('两次输入的密码不一致');
          mutation.mutate();
        }}
      >
        <FormField
          label="用户名"
          tone="glass"
          value={userName}
          onChange={(event) => setUserName(event.target.value)}
          autoComplete="username"
          aria-label="用户名"
        />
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
        {error ? <p className="mt-3 rounded-control bg-danger/15 px-3 py-2 text-kicker text-danger">{error}</p> : null}
        <button type="submit" disabled={mutation.isPending} className="auth-submit">
          {mutation.isPending ? '注册中…' : '注册'}
        </button>
      </form>
    </AuthShell>
  );
}
