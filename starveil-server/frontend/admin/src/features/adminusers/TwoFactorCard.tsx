import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import QRCode from 'qrcode';
import { ApiError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';

type TOTPStatus = {
  enabled: boolean;
  secret?: string;
  url?: string;
};

/**
 * 当前登录管理员的两步验证设置。
 *
 * 未启用时服务端每次 GET 生成一个临时 secret；用户把 secret 加进
 * Authenticator（或扫 otpauth URL）并输入当前 6 位码后才落库。
 * 关闭必须重新输入口令，防止会话被劫持后直接关掉。
 */
export function TwoFactorCard() {
  const queryClient = useQueryClient();
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [qr, setQr] = useState('');
  const [actionError, setActionError] = useState('');
  const [busy, setBusy] = useState(false);

  const query = useQuery({
    queryKey: ['admin', 'totp'],
    queryFn: () => api.get<TOTPStatus>('totp'),
    staleTime: 30_000,
  });

  const status = query.data ?? null;
  const error = actionError || (query.error ? errorText(query.error, '读取两步验证状态失败') : '');

  useEffect(() => {
    if (!status?.url || status.enabled) {
      setQr('');
      return;
    }
    let cancelled = false;
    void QRCode.toDataURL(status.url, { margin: 1, width: 160 })
      .then((data) => {
        if (!cancelled) setQr(data);
      })
      .catch(() => {
        if (!cancelled) setQr('');
      });
    return () => {
      cancelled = true;
    };
  }, [status]);

  async function enable() {
    if (!status?.secret) return;
    setBusy(true);
    setActionError('');
    try {
      await api.post('totp', { secret: status.secret, code });
      setCode('');
      await queryClient.invalidateQueries({ queryKey: ['admin', 'totp'] });
    } catch (err) {
      setActionError(errorText(err, '启用失败，请检查动态码'));
    } finally {
      setBusy(false);
    }
  }

  async function disable() {
    setBusy(true);
    setActionError('');
    try {
      await api.del('totp', { password });
      setPassword('');
      await queryClient.invalidateQueries({ queryKey: ['admin', 'totp'] });
    } catch (err) {
      setActionError(err instanceof ApiError && err.code === 401 ? '口令错误' : errorText(err, '关闭失败，请检查口令'));
    } finally {
      setBusy(false);
    }
  }

  if (!status) {
    return <p className="text-xs text-fg3">{error || '读取两步验证状态…'}</p>;
  }

  return (
    <section className="flex flex-col gap-2 border-b border-line pb-3">
      <div className="flex items-center gap-2">
        <h4 className="text-xs font-semibold text-fg">我的两步验证</h4>
        <span className={`badge ${status.enabled ? 'badge-ok' : 'badge-warn'}`}>
          {status.enabled ? '已启用' : '未启用'}
        </span>
      </div>

      {status.enabled ? (
        <>
          <p className="text-xs text-fg3">登录时除口令外还要输入 Authenticator 的 6 位动态码。</p>
          <label className="flex flex-col gap-1.5" htmlFor="totp-off-password">
            <span className="text-xs text-fg3">关闭需验证当前口令</span>
            <input
              id="totp-off-password"
              className="ctl"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          <button
            type="button"
            className="btn btn-ghost"
            disabled={busy || password.length === 0}
            onClick={() => void disable()}
          >
            关闭两步验证
          </button>
        </>
      ) : (
        <>
          <p className="text-xs text-fg3">用 Google Authenticator / 1Password 扫描二维码，或手动输入 secret。</p>
          {qr ? <img src={qr} alt="两步验证二维码" className="h-40 w-40 rounded bg-onimage p-1" /> : null}
          <code className="break-all rounded bg-tile2 px-2 py-1 text-xs text-fg2">{status.secret}</code>
          <label className="flex flex-col gap-1.5" htmlFor="totp-enable-code">
            <span className="text-xs text-fg3">输入 Authenticator 当前 6 位码</span>
            <input
              id="totp-enable-code"
              className="ctl"
              inputMode="numeric"
              maxLength={6}
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
            />
          </label>
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy || code.length !== 6}
            onClick={() => void enable()}
          >
            启用两步验证
          </button>
        </>
      )}
      {error ? <p className="text-xs text-tomato">{error}</p> : null}
    </section>
  );
}
