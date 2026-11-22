import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Bank, UploadSimple } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys, useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { PageHeader } from '@/shared/ui/PageHeader';
import { FormField } from '@/shared/ui/FormField';
import { Chip } from '@/shared/ui/Chip';
import { buttonClass } from '@/shared/ui/Button';
import { applyWithdraw, fetchGoldTip, uploadWithdrawQr } from './api';

const METHODS = [
  { code: 'alipay', label: '支付宝', placeholder: '支付宝账号' },
  { code: 'wxpay', label: '微信', placeholder: '微信号' },
  { code: 'bank', label: '银行卡', placeholder: '开户行 + 卡号' },
] as const;

export function WithdrawPage() {
  const session = useSession();
  const queryClient = useQueryClient();
  const tip = useQuery({
    queryKey: ['withdraw', 'tip'],
    queryFn: fetchGoldTip,
    enabled: Boolean(session.data),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });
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
            index="Cash out"
            eyebrow="Withdraw"
            title="提现"
            lead={tip.data?.msg || '提交申请后由人工审核，审核结果不在本次响应里。'}
          />
          {tip.data?.info ? <p className="mt-3 text-micro text-tertiary">{tip.data.info}</p> : null}

          <section className="surface-panel mt-10 p-6 md:p-8">
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField
                label="提现金额（元）"
                type="number"
                min="0"
                step="0.01"
                value={amount}
                onChange={(event) => setAmount(event.target.value)}
                aria-label="提现金额"
                placeholder="0.00"
              />
              <label className="block">
                <span className="mb-2 block text-micro text-secondary">收款方式</span>
                <select
                  value={method}
                  onChange={(event) => setMethod(event.target.value)}
                  aria-label="收款方式"
                  className="h-12 w-full rounded-control bg-canvas px-3.5 text-body text-primary outline-none"
                >
                  {METHODS.map((item) => (
                    <option key={item.code} value={item.code}>
                      {item.label}
                    </option>
                  ))}
                </select>
              </label>
            </div>

            <div className="mt-4">
              <FormField
                label="收款账号"
                value={accountInfo}
                onChange={(event) => setAccountInfo(event.target.value)}
                aria-label="收款账号"
                placeholder={current.placeholder}
              />
            </div>
            <div className="mt-4">
              <FormField
                label="真实姓名"
                value={realname}
                onChange={(event) => setRealname(event.target.value)}
                aria-label="真实姓名"
                placeholder="与收款账号一致"
              />
            </div>

            <div className="mt-5">
              <span className="mb-2 block text-micro text-secondary">收款码（可选，2MB 以内）</span>
              <div className="flex items-center gap-2">
                {METHODS.map((item) => (
                  <Chip key={item.code} active={method === item.code} onClick={() => setMethod(item.code)} className="h-8 px-3 text-micro">
                    {item.label}
                  </Chip>
                ))}
              </div>
              <label className="mt-3 flex cursor-pointer items-center gap-2.5 rounded-control bg-canvas px-3.5 py-3.5 text-kicker text-secondary transition-colors hover:bg-sunken">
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
              onClick={() => {
                setError('');
                submit.mutate();
              }}
              className={buttonClass('primary', 'lg', 'mt-6 w-full')}
            >
              <Bank className="size-4" aria-hidden />
              {submit.isPending ? '提交中…' : '提交提现申请'}
            </button>

            {error ? <p className="mt-4 rounded-control bg-danger/10 px-3.5 py-2.5 text-kicker text-danger">{error}</p> : null}
            {notice ? <p className="mt-4 rounded-control bg-accent-soft px-3.5 py-2.5 text-kicker text-accent">{notice}</p> : null}
            <p className="mt-4 text-micro leading-5 text-tertiary">
              提现按账户积分结算，失败会返回具体原因；页面不在本地扣减余额，提交后重新读取账户。
            </p>
          </section>
        </div>
      </main>
    </AuthGate>
  );
}
