import { useState } from 'react';
import { ArrowUpRight, X } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { adHref, activeAd } from './ad';

/** 横幅广告：后台 `sdk_banner` 的 Web 出口，统一放在页脚上方。 */
export function BannerAd() {
  const startup = useStartup();
  const ad = activeAd(startup.data?.ads?.sdk_banner);
  const [closed, setClosed] = useState(false);

  if (!ad || closed) return null;
  const href = adHref(ad);

  const body = (
    <>
      {ad.image ? <img src={ad.image} alt={ad.title || '广告'} className="sf-ad-banner-img" /> : null}
      <span className="sf-ad-banner-copy">
        <span className="sf-ad-banner-kicker">广告</span>
        <span className="sf-ad-banner-title">{ad.title || '精选推荐'}</span>
        {ad.subtitle ? <span className="sf-ad-banner-sub">{ad.subtitle}</span> : null}
      </span>
      {href ? (
        <span className="sf-ad-banner-cta">
          查看
          <ArrowUpRight className="size-3.5" aria-hidden />
        </span>
      ) : null}
    </>
  );

  return (
    <section className="sf-ad-banner-wrap" aria-label="广告">
      <div className="page-shell">
        <div className="sf-ad-banner">
          {href ? (
            <a href={href} className="sf-ad-banner-link" target="_blank" rel="noopener noreferrer">
              {body}
            </a>
          ) : (
            <div className="sf-ad-banner-link">{body}</div>
          )}
          <button
            type="button"
            className="sf-ad-banner-close"
            aria-label="关闭广告"
            onClick={() => setClosed(true)}
          >
            <X className="size-3.5" aria-hidden />
          </button>
        </div>
      </div>
    </section>
  );
}
