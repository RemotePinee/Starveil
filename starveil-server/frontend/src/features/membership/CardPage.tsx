import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Ticket } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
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
      <main className="mx-auto w-full max-w-3xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <p className="mt-3 text-kicker tracking-[0.18em] text-aqua">CARD</p>
        <h1 className="mt-2 text-3xl font-semibold text-ink-50">卡密兑换</h1>
        <p className="mt-2 text-kicker leading-6 text-ink-300">
          新卡是单码，直接粘贴；历史「卡号-密码」格式也能识别。
        </p>

        <section className="mt-7 rounded-card border border-ink-700 bg-ink-900/40 p-5 md:p-6">
          <label className="block">
            <span className="mb-2 block text-micro text-ink-300">卡密</span>
            <span className="flex items-center gap-2 rounded-control border border-ink-600 bg-ink-850 px-3 focus-within:border-aqua">
              <Ticket className="size-4 shrink-0 text-ink-500" aria-hidden />
              <input
                value={code}
                onChange={(event) => setCode(event.target.value.toUpperCase().slice(0, 32))}
                autoComplete="off"
                spellCheck={false}
                aria-label="卡密"
                placeholder="输入卡密"
                className="min-w-0 flex-1 bg-transparent py-3 font-mono text-body tracking-wider text-ink-50 placeholder:font-sans placeholder:tracking-normal placeholder:text-ink-500 focus:outline-none"
              />
            </span>
          </label>

          <button
            type="button"
            disabled={!code.trim() || mutation.isPending}
            onClick={() => {
              setError('');
              mutation.mutate();
            }}
            className="mt-4 w-full rounded-control bg-aqua py-3 text-body font-semibold text-void transition hover:bg-aqua-soft disabled:opacity-50"
          >
            {mutation.isPending ? '兑换中…' : '兑换'}
          </button>

          {error ? <p className="mt-3 rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}
          {notice ? <p className="mt-3 rounded-control bg-aqua/10 px-3 py-2 text-kicker text-aqua-soft">{notice}</p> : null}
          <p className="mt-3 text-micro leading-5 text-ink-500">
            兑换成功后按卡类型到账：会员卡延长会员期限，金币卡充入金币。页面不缓存余额，会重新读取账户。
          </p>
        </section>

        <div className="mt-6">
          <Link to="/me/vip" className="text-kicker text-aqua transition hover:text-aqua-soft">
            也可以直接开通会员 →
          </Link>
        </div>
      </main>
    </AuthGate>
  );
}
