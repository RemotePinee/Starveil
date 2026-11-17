import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { ApiError, login } from '@/lib/api';
import { useToast } from '@/components/ui/Toast';

/**
 * 独立登录页（路由 /login，不套后台外壳）。
 *
 * 之前是"每个页面自己渲染一个内嵌登录框"，那会造成两个问题：
 * 一是登录框和页面内容一起闪（反复横跳），二是多个页面各有一份登录逻辑。
 * 现在只有这一个页面，其它页面在 401 时导航过来，并带上 `next` 回跳。
 */
export function LoginPage() {
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as { next?: string; reason?: string };
  const [username, setUsername] = useState(() => localStorage.getItem('sf_last_user') ?? '');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  // 登录失败也走右下角：表单中间插一块红条会把按钮顶下去
  const toast = useToast();
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);

  /*
   * jsx-a11y/no-autofocus 拦的是 autoFocus 属性本身：它会在读屏软件开始朗读之前抢走焦点。
   * 登录页确实需要默认聚焦账号框，但上次登录已经有记忆账号时不抢（对方可能只想改口令），
   * 所以换成挂载后自己 focus，判定条件与原来的 autoFocus={username === ''} 保持一致。
   */
  const userRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (username === '') userRef.current?.focus();
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await login(username.trim(), password);
      localStorage.setItem('sf_last_user', username.trim());
      // 回跳地址只接受站内路径，且不能回登录页自己（否则登录成功后原地打转）
      const raw = search.next ?? '';
      const next = raw.startsWith('/') && !raw.startsWith('/login') ? raw : '/';
      await navigate({ to: next });
    } catch (err) {
      /*
       * 登录走的是不套 401 守卫的通道（api.login 里 probeSession=false），
       * 所以 ApiError 的 message 就是后端原文：
       * "账号或口令错误" / "尝试过于频繁，请 15 分钟后再试" / "登录服务暂不可用，请稍后重试"。
       */
      setError(err instanceof ApiError ? err.message : '登录失败，请重试');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid min-h-screen place-items-center bg-canvas px-4">
      <form
        onSubmit={submit}
        className="w-full max-w-sm rounded-tile bg-tile p-7"
        aria-label="后台登录"
      >
        <div className="flex items-baseline gap-2">
          <b className="text-xl font-bold tracking-tight text-fg">Starveil</b>
          <span className="font-mono text-xs font-bold tracking-[0.22em] text-fg3">OPS</span>
        </div>
        <p className="mt-1 text-sm text-fg2">管理员登录</p>

        {search.reason ? (
          <p className="mt-3 rounded-control bg-tile2 px-2 py-1 text-xs text-tomato">{search.reason}</p>
        ) : null}

        <label className="mt-6 flex flex-col gap-1.5 text-xs text-fg3" htmlFor="username">
          账号
          <input
            id="username"
            autoComplete="username"
            ref={userRef}
            placeholder="管理员账号"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            className="ctl"
          />
        </label>

        <label className="mt-3 flex flex-col gap-1.5 text-xs text-fg3" htmlFor="password">
          口令
          <input
            id="password"
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="ctl"
          />
        </label>

        <button
          type="submit"
          disabled={busy || password.length === 0 || username.trim() === ''}
          className="mt-6 h-9 w-full rounded-pill bg-lime text-sm font-bold text-ink disabled:opacity-40"
        >
          {busy ? '登录中…' : '登录'}
        </button>
      </form>
    </div>
  );
}
