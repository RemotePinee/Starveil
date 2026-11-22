import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Ticket } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { PageHeader } from '@/shared/ui/PageHeader';
import { FormField } from '@/shared/ui/FormField';
import { buttonClass } from '@/shared/ui/Button';
import { redeemCard } from './api';

function resultText(type: string, value: number): string {
  if (type === 'vip') return `兑换成功，会员已延长 ${value} 天`;
  if (type === 'gold') return `兑换成功，获得 ${value} 金币`;
  return '兑换成功';
}

export function CardPage() {
  const queryClient = useQueryClient();
  const [code, setCode] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const mutation = useMutation({
    mutationFn: () => redeemCard(code),
    onSuccess: (data) => {
      setNotice(resultText(data.card_type, data.card_value));
      setError('');
      setCode('');
      void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
    },
    onError: (err) => {
      setNotice('');
      setError(err instanceof ApiError ? err.message : '兑换失败，请稍后重试');
    },
  });

  return (
    <AuthGate title="登录后使用卡密" hint="会员卡与金币卡都从同一个入口兑换。">
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <Link
            to="/me"
            className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            个人中心
          </Link>
          <PageHeader
            index="Redeem"
            eyebrow="Card"
            title="卡密兑换"
            lead="新卡是单码，直接粘贴；历史「卡号-密码」格式也能识别。"
          />

          <section className="surface-panel mt-10 p-6 md:p-8">
            <FormField
              label="卡密"
              icon={<Ticket className="size-4" aria-hidden />}
              value={code}
              onChange={(event) => setCode(event.target.value.toUpperCase().slice(0, 32))}
              autoComplete="off"
              spellCheck={false}
              aria-label="卡密"
              placeholder="输入卡密"
              className="font-mono tracking-wider placeholder:font-sans placeholder:tracking-normal"
            />

            <button
              type="button"
              disabled={!code.trim() || mutation.isPending}
              onClick={() => {
                setError('');
                mutation.mutate();
              }}
              className={buttonClass('primary', 'lg', 'mt-5 w-full')}
            >
              {mutation.isPending ? '兑换中…' : '兑换'}
            </button>

            {error ? <p className="mt-4 rounded-control bg-danger/10 px-3.5 py-2.5 text-kicker text-danger">{error}</p> : null}
            {notice ? <p className="mt-4 rounded-control bg-accent-soft px-3.5 py-2.5 text-kicker text-accent">{notice}</p> : null}
            <p className="mt-5 text-micro leading-5 text-tertiary">
              兑换成功后按卡类型到账：会员卡延长会员期限，金币卡充入金币。页面不缓存余额，会重新读取账户。
            </p>
          </section>

          <div className="mt-6">
            <Link to="/me/vip" className="text-kicker text-accent transition-colors hover:text-primary">
              也可以直接开通会员 →
            </Link>
          </div>
        </div>
      </main>
    </AuthGate>
  );
}
