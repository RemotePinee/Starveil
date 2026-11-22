import { useEffect, useState } from 'react';
import { useStartup } from '@/shared/api/config';
import { X } from '@phosphor-icons/react';
import { adHref, activeAd, adSeconds } from './ad';

/**
 * 暂停贴片：只占满播放器画面，不做居中的横条弹窗。
 *
 * 用户主动暂停时出现，倒计时结束才允许关闭；继续播放 component 会被卸载，
 * 下一次暂停重新计时。
 */
export function PauseAd({ onClose }: { onClose: () => void }) {
  const startup = useStartup();
  const ad = activeAd(startup.data?.ads?.player_pause);
  const [remaining, setRemaining] = useState(() => (ad ? adSeconds(ad) : 0));

  useEffect(() => {
    if (ad) setRemaining(adSeconds(ad));
  }, [ad]);

  useEffect(() => {
    if (!ad || remaining <= 0) return;
    const timer = window.setTimeout(() => setRemaining((value) => Math.max(0, value - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [ad, remaining]);

  if (!ad) return null;
  const href = adHref(ad);

  return (
    <div className="sf-ad-pause" role="region" aria-label="暂停广告">
      <div className="sf-ad-pause-card">
        {ad.image ? (
          <img className="sf-ad-pause-media" src={ad.image} alt={ad.title || '广告'} />
        ) : (
          <div className="sf-ad-fallback" aria-hidden>
            广告
          </div>
        )}
        <span className="sf-ad-badge">广告</span>
        <div className="sf-ad-pause-copy">
          <p className="sf-ad-pause-title">{ad.title || '暂停一下，看点推荐'}</p>
          {ad.subtitle ? <p className="sf-ad-pause-sub">{ad.subtitle}</p> : null}
          {href ? (
            <a href={href} className="sf-ad-cta" target="_blank" rel="noopener noreferrer">
              了解更多
            </a>
          ) : null}
        </div>
        <button
          type="button"
          className="sf-ad-pause-close"
          onClick={onClose}
          disabled={remaining > 0}
          aria-label="关闭暂停广告"
        >
          {remaining > 0 ? `${remaining}s 后可关闭` : '关闭'}
          <X className="size-3.5" aria-hidden />
        </button>
      </div>
    </div>
  );
}
