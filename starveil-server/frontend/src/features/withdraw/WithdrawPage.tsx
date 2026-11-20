import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Bank, UploadSimple } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys, useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { applyWithdraw, fetchGoldTip, uploadWithdrawQr } from './api';

const METHODS = [
  { code: 'alipay', label: '支付宝', placeholder: '支付宝账号' },
  { code: 'wxpay', label: '微信', placeholder: '微信号' },
  { code: 'bank', label: '银行卡', placeholder: '开户行 + 卡号' },
] as const;

export function WithdrawPage() {
  const session = useSession();
  const queryClient = useQueryClient();
  const tip = useQuery({ queryKey: ['withdraw', 'tip'], queryFn: fetchGoldTip, enabled: Boolean(session.data), staleTime: 5 * 60 * 1000, retry: 1 });
  const [amount, setAmount] = useState('');
  const [method, setMethod] = useState<string>('alipay');
  const [accountInfo, setAccountInfo] = useState('');
  const [realname, setRealname] = useState('');
  const [qrcode, setQrcode] = useState('');
  const [fileName, setFileName] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const current = METHODS.find((item) => item.code === method) ?? METHODS[0];
  const upload = useMutation({
    mutationFn: (file: File) => uploadWithdrawQr(file),
    onSuccess: (data) => {
      setQrcode(data.file);
      setError('');
    },
    onError: (err) => setError(err instanceof ApiError ? err.message : '收款码上传失败'),
  });
  const submit = useMutation({
    mutationFn: () =>
      applyWithdraw({
        amount: Number(amount),
        method,
        accountInfo: accountInfo.trim(),
        realname: realname.trim(),
        qrcode,
      }),
    onSuccess: (data) => {
      setNotice(data.info || '提交成功');
      setError('');
      setAmount('');
      setAccountInfo('');
      setRealname('');
      setQrcode('');
      setFileName('');
      void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
    },
    onError: (err) => {
      setNotice('');
      setError(err instanceof ApiError ? err.message : '提现申请失败，请稍后重试');
    },
  });

  const pickFile = (file: File | undefined) => {
    if (!file) return;
    if (!file.type.startsWith('image/') || file.size > 2 * 1024 * 1024) {
      setError('收款码必须是 2MB 以内的图片');
      return;
    }
    setFileName(file.name);
    setError('');
    upload.mutate(file);
  };

  return (
    <AuthGate title="登录后申请提现" hint="提现用到账户积分与收款信息，必须登录。">
      <main className="mx-auto w-full max-w-3xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <p className="mt-3 text-kicker tracking-[0.18em] text-aqua">WITHDRAW</p>
        <h1 className="mt-2 text-3xl font-semibold text-ink-50">提现</h1>
        <p className="mt-2 text-kicker leading-6 text-ink-300">
          {tip.data?.msg || '提交申请后由人工审核，审核结果不在本次响应里。'}
        </p>
        {tip.data?.info ? <p className="mt-1 text-micro text-ink-500">{tip.data.info}</p> : null}

        <section className="mt-7 rounded-card border border-ink-700 bg-ink-900/40 p-5 md:p-6">
          <div className="grid gap-4 sm:grid-cols-2">
            <label className="block">
              <span className="mb-1.5 block text-micro text-ink-300">提现金额（元）</span>
              <input
                type="number"
                min="0"
                step="0.01"
                value={amount}
                onChange={(event) => setAmount(event.target.value)}
                aria-label="提现金额"
                className="w-full rounded-control border border-ink-600 bg-ink-850 px-3 py-3 text-body text-ink-50 focus:border-aqua focus:outline-none"
                placeholder="0.00"
              />
            </label>
            <label className="block">
              <span className="mb-1.5 block text-micro text-ink-300">收款方式</span>
              <select
                value={method}
                onChange={(event) => setMethod(event.target.value)}
                aria-label="收款方式"
                className="w-full rounded-control border border-ink-600 bg-ink-850 px-3 py-3 text-body text-ink-50 focus:border-aqua focus:outline-none"
              >
                {METHODS.map((item) => (
                  <option key={item.code} value={item.code}>{item.label}</option>
                ))}
              </select>
            </label>
          </div>

          <label className="mt-4 block">
            <span className="mb-1.5 block text-micro text-ink-300">收款账号</span>
            <input
              value={accountInfo}
              onChange={(event) => setAccountInfo(event.target.value)}
              aria-label="收款账号"
              className="w-full rounded-control border border-ink-600 bg-ink-850 px-3 py-3 text-body text-ink-50 focus:border-aqua focus:outline-none"
              placeholder={current.placeholder}
            />
          </label>

          <label className="mt-4 block">
            <span className="mb-1.5 block text-micro text-ink-300">真实姓名</span>
            <input
              value={realname}
              onChange={(event) => setRealname(event.target.value)}
              aria-label="真实姓名"
              className="w-full rounded-control border border-ink-600 bg-ink-850 px-3 py-3 text-body text-ink-50 focus:border-aqua focus:outline-none"
              placeholder="与收款账号一致"
            />
          </label>

          <div className="mt-4">
            <span className="mb-1.5 block text-micro text-ink-300">收款码（可选，2MB 以内）</span>
            <label className="flex cursor-pointer items-center gap-2 rounded-control border border-dashed border-ink-600 bg-ink-850 px-3 py-3 text-kicker text-ink-300 transition hover:border-aqua">
              <UploadSimple className="size-4" aria-hidden />
              {upload.isPending ? '上传中…' : qrcode ? `已上传：${fileName || '收款码'}` : '选择图片'}
              <input
                type="file"
                accept="image/*"
                className="sr-only"
                onChange={(event) => pickFile(event.target.files?.[0])}
              />
            </label>
          </div>

          <button
            type="button"
            disabled={submit.isPending || !amount || !accountInfo.trim() || !realname.trim() || upload.isPending}
            onClick={() => { setError(''); submit.mutate(); }}
            className="mt-5 inline-flex w-full items-center justify-center gap-2 rounded-control bg-aqua py-3 text-body font-semibold text-void transition hover:bg-aqua-soft disabled:opacity-50"
          >
            <Bank className="size-4" aria-hidden />
            {submit.isPending ? '提交中…' : '提交提现申请'}
          </button>

          {error ? <p className="mt-3 rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}
          {notice ? <p className="mt-3 rounded-control bg-aqua/10 px-3 py-2 text-kicker text-aqua-soft">{notice}</p> : null}
          <p className="mt-3 text-micro leading-5 text-ink-500">
            提现按账户积分结算，失败会返回具体原因；页面不在本地扣减余额，提交后重新读取账户。
          </p>
        </section>
      </main>
    </AuthGate>
  );
}
