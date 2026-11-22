import { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { ArrowUpRight, X } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { adHref, activeAd, adSeconds } from './ad';

/**
 * 开屏广告：后台 `sdk_startup` 的 Web 出口。
 *
 * 只在当前标签页首次出现，用 sessionStorage 去重；刷新会再出现一次，
 * 这是运营能验证素材已生效的最短路径，也不会像 localStorage 那样长期打扰用户。
 */
export function SplashAd() {
  const startup = useStartup();
  const ad = activeAd(startup.data?.ads?.sdk_startup);
  const [dismissed, setDismissed] = useState(false);
  const [remaining, setRemaining] = useState(0);

  const key = ad ? `starveil.splash.${ad.description || ad.image || ad.title}` : '';

  useEffect(() => {
    if (!ad || !key) return;
    let seen = false;
    try {
      seen = sessionStorage.getItem(key) === '1';
    } catch {
      // 隐私模式读不了 sessionStorage：仍然展示，但不做跨刷新去重。
    }
    if (seen) {
      setDismissed(true);
      return;
    }
    setDismissed(false);
    setRemaining(adSeconds(ad));
    try {
      sessionStorage.setItem(key, '1');
    } catch {
      // 同上，存不了不影响本次展示。
    }
  }, [ad, key]);

  useEffect(() => {
    if (!ad || dismissed || remaining <= 0) return;
    const timer = window.setTimeout(() => setRemaining((value) => Math.max(0, value - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [ad, dismissed, remaining]);

  if (!ad || dismissed || typeof document === 'undefined') return null;

  const href = adHref(ad);

  return createPortal(
    <div className="sf-ad-splash" role="dialog" aria-modal="true" aria-label="开屏广告">
      <div className="sf-ad-splash-card">
        <div className="sf-ad-splash-media">
          {ad.image ? (
            <img src={ad.image} alt={ad.title || '广告'} />
          ) : (
            <div className="sf-ad-fallback" aria-hidden>
              <span>STARVEIL</span>
            </div>
          )}
          <span className="sf-ad-badge">广告</span>
        </div>
        <div className="sf-ad-splash-copy">
          <div className="min-w-0">
            <p className="sf-ad-splash-title">{ad.title || '精选推荐'}</p>
            {ad.subtitle ? <p className="sf-ad-splash-sub">{ad.subtitle}</p> : null}
          </div>
          {href ? (
            <a href={href} className="sf-ad-cta" target="_blank" rel="noopener noreferrer">
              了解详情
              <ArrowUpRight className="size-3.5" aria-hidden />
            </a>
          ) : null}
        </div>
        <button
          type="button"
          className="sf-ad-splash-close"
          onClick={() => setDismissed(true)}
          disabled={remaining > 0}
        >
          {remaining > 0 ? `跳过 ${remaining}s` : '关闭'}
          <X className="size-3.5" aria-hidden />
        </button>
      </div>
    </div>,
    document.body,
  );
}
