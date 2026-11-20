import { Link } from '@tanstack/react-router';
import { Crown, LockKey, Sparkle } from '@phosphor-icons/react';

type Props = {
  pointsPrice: number;
  points: number;
  loggedIn: boolean;
  canPoints: boolean;
  canVip: boolean;
  busy: boolean;
  notice: string;
  redirect: string;
  onUnlock: () => void;
};

/** 付费墙面板：按服务端能力位画按钮，缺哪个能力就不画。 */
export function UnlockPanel({
  pointsPrice,
  points,
  loggedIn,
  canPoints,
  canVip,
  busy,
  notice,
  redirect,
  onUnlock,
}: Props) {
  return (
    <div className="absolute inset-0 grid place-items-center bg-scrim px-4 backdrop-blur-sm">
      <div className="w-full max-w-md rounded-card border border-ink-700 bg-ink-900 p-6 text-center">
        <LockKey className="mx-auto size-8 text-gold" aria-hidden />
        <h2 className="mt-3 text-title font-semibold text-ink-50">本集需解锁后观看</h2>
        <p className="mt-1 text-kicker text-ink-300">
          {pointsPrice > 0 ? `单集 ${pointsPrice} 积分` : '运营未配置单集价格'}
          {loggedIn ? `，当前 ${points} 积分` : '，登录后可购买'}
        </p>

        <div className="mt-5 flex flex-col gap-2">
          {!loggedIn ? (
            <Link
              to="/login"
              search={{ redirect }}
              className="rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void transition hover:bg-aqua-soft"
            >
              登录后解锁
            </Link>
          ) : null}

          {loggedIn && canPoints && pointsPrice > 0 ? (
            <button
              type="button"
              onClick={onUnlock}
              disabled={busy}
              className="inline-flex items-center justify-center gap-2 rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void transition hover:bg-aqua-soft disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Sparkle className="size-4" aria-hidden />
              {busy ? '解锁中…' : `${pointsPrice} 积分解锁本集`}
            </button>
          ) : null}

          {loggedIn && canVip ? (
            <Link
              to="/me/vip"
              className="inline-flex items-center justify-center gap-2 rounded-pill border border-gold px-5 py-2.5 text-kicker font-semibold text-gold transition hover:bg-gold/10"
            >
              <Crown className="size-4" aria-hidden />
              开通会员，全站畅看
            </Link>
          ) : null}

          <Link to="/me/points" className="text-micro text-ink-300 underline-offset-4 hover:text-aqua hover:underline">
            积分不够？去做任务
          </Link>
        </div>

        {notice ? <p className="mt-4 text-micro text-coral">{notice}</p> : null}
        <p className="mt-4 text-micro text-ink-500">试看结束不等于播放失败，解锁后从当前进度继续。</p>
      </div>
    </div>
  );
}
