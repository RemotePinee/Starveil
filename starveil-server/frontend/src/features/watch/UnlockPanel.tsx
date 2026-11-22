import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { Crown, LockKey, Sparkle } from '@phosphor-icons/react';
import { RewardAdDialog } from '@/shared/ads/RewardAdDialog';
import { activeAd } from '@/shared/ads/ad';
import { useStartup } from '@/shared/api/config';
import { buttonClass } from '@/shared/ui/Button';

type Props = {
  vodId: number;
  nid: number;
  pointsPrice: number;
  points: number;
  loggedIn: boolean;
  canPoints: boolean;
  canVip: boolean;
  canAd: boolean;
  busy: boolean;
  notice: string;
  redirect: string;
  onUnlock: () => void;
  onAdUnlocked: () => void;
};

/** 付费墙面板：按服务端能力位画按钮，缺哪个能力就不画。 */
export function UnlockPanel({
  vodId,
  nid,
  pointsPrice,
  points,
  loggedIn,
  canPoints,
  canVip,
  canAd,
  busy,
  notice,
  redirect,
  onUnlock,
  onAdUnlocked,
}: Props) {
  const [adOpen, setAdOpen] = useState(false);
  const startup = useStartup();
  const rewardSlot = startup.data?.ads?.sdk_excitation;
  const rewardVideo = (startup.data?.ads?.ad_reward_video || '').trim();
  const adReady = Boolean(activeAd(rewardSlot)) || Boolean(rewardSlot?.status === 1 && rewardVideo);

  return (
    <div className="absolute inset-0 grid place-items-center bg-scrim px-4 backdrop-blur-md">
      <div className="surface-panel w-full max-w-md p-7 text-center">
        <span className="mx-auto grid size-14 place-items-center rounded-pill bg-gold/12 text-gold">
          <LockKey className="size-6" aria-hidden />
        </span>
        <h2 className="display-title mt-5 text-heading text-primary">本集需解锁后观看</h2>
        <p className="mt-2 text-body text-secondary">
          {pointsPrice > 0 ? `单集 ${pointsPrice} 积分` : '运营未配置单集价格'}
          {loggedIn ? `，当前 ${points} 积分` : '，登录后可购买'}
        </p>

        <div className="mt-7 flex flex-col gap-2.5">
          {!loggedIn ? (
            <Link to="/login" search={{ redirect }} className={buttonClass('primary', 'md')}>
              登录后解锁
            </Link>
          ) : null}

          {loggedIn && canPoints && pointsPrice > 0 ? (
            <button type="button" onClick={onUnlock} disabled={busy} className={buttonClass('primary', 'md')}>
              <Sparkle className="size-4" aria-hidden />
              {busy ? '解锁中…' : `${pointsPrice} 积分解锁本集`}
            </button>
          ) : null}

          {loggedIn && canAd && adReady ? (
            <button type="button" onClick={() => setAdOpen(true)} className={buttonClass('primary', 'md')}>
              看广告解锁本集
            </button>
          ) : null}

          {loggedIn && canVip ? (
            <Link to="/me/vip" className={buttonClass('secondary', 'md', 'bg-gold/12 text-gold hover:bg-gold/20')}>
              <Crown className="size-4" aria-hidden />
              开通会员，全站畅看
            </Link>
          ) : null}

          <Link to="/me/points" className="mt-1 text-micro text-secondary transition-colors hover:text-accent">
            积分不够？去做任务
          </Link>
        </div>

        {notice ? <p className="mt-4 text-micro text-danger">{notice}</p> : null}
        <p className="mt-5 text-micro text-tertiary">试看结束不等于播放失败，解锁后从当前进度继续。</p>
      </div>

      <RewardAdDialog
        open={adOpen}
        vodId={vodId}
        nid={nid}
        onClose={() => setAdOpen(false)}
        onUnlocked={onAdUnlocked}
      />
    </div>
  );
}
