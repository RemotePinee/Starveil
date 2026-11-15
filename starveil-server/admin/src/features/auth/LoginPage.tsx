import { useState, type FormEvent } from 'react';
import { login } from '@/lib/api';

/** 登录页：单口令，成功后由调用方重新拉数据。 */
export function LoginPage({ onSuccess, reason }: { onSuccess: () => void; reason?: string }) {
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await login(password);
      onSuccess();
    } catch (err) {
      setError(err instanceof Error ? err.message : '登录失败');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid h-full place-items-center bg-canvas">
      <form
        onSubmit={submit}
        className="w-full max-w-sm rounded-tile bg-tile p-6"
        aria-label="后台登录"
      >
        <div className="flex items-baseline gap-2">
          <b className="text-lg font-bold tracking-tight">Starveil</b>
          <span className="font-mono text-xs font-bold tracking-[0.22em] text-fg3">OPS</span>
        </div>
        <p className="mt-1 text-sm text-fg2">输入后台口令继续</p>
        {reason ? (
          <p className="mt-2 rounded-control bg-tile2 px-2 py-1 text-xs text-tomato">{reason}</p>
        ) : null}

        <label className="mt-5 block text-sm text-fg2" htmlFor="password">
          口令
        </label>
        <input
          id="password"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          className="mt-2 w-full rounded-control bg-tile2 px-3 py-2 text-base text-fg outline-none
                     focus-visible:outline-2 focus-visible:outline-lime"
        />

        {error ? (
          <p role="alert" className="mt-3 rounded-chip bg-tomato px-2 py-1 text-xs text-ink">
            {error}
          </p>
        ) : null}

        <button
          type="submit"
          disabled={busy || password.length === 0}
          className="mt-5 h-9 w-full rounded-pill bg-lime text-sm font-bold text-ink disabled:opacity-40"
        >
          {busy ? '登录中…' : '登录'}
        </button>
      </form>
    </div>
  );
}
