import { Fragment, type ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import {
  Clock,
  Crown,
  DeviceMobile,
  FilmSlate,
  Heart,
  Sparkle,
  Star,
  UserCircle,
} from '@phosphor-icons/react';
import { useSite, useStartup } from '@/shared/api/config';
import { safeExternalHref } from '@/shared/lib/format';
import footerArt from '@/assets/footer-art.webp';

const CATEGORY_LINKS = [
  { to: '/filter', label: '片库', icon: FilmSlate },
  { to: '/rank', label: '榜单', icon: Star },
  { to: '/shortplay', label: '短剧', icon: DeviceMobile },
  { to: '/topic', label: '专题', icon: Sparkle },
] as const;

const RECOMMEND_LINKS = [
  { to: '/filter', label: '最新上映', icon: Clock, search: undefined },
  { to: '/filter', label: '热门推荐', icon: Sparkle, search: { by: 'hits' } },
  { to: '/filter', label: '评分最高', icon: Star, search: { by: 'score' } },
  { to: '/rank', label: '总榜', icon: Crown, search: { tab: 'list' } },
] as const;

const USER_LINKS = [
  { to: '/me/favs', label: '我的收藏', icon: Heart },
  { to: '/me/history', label: '观看历史', icon: Clock },
  { to: '/me', label: '个人中心', icon: UserCircle },
  { to: '/me/vip', label: '会员中心', icon: Crown },
] as const;

const HELP_LINKS = [
  { to: '/about', label: '帮助中心' },
  { to: '/terms', label: '用户协议', search: { doc: 'terms' }, configured: 'agreement_url' },
  { to: '/me/feedback', label: '意见反馈' },
  { to: '/terms', label: '隐私政策', search: { doc: 'privacy' }, configured: 'privacy_url' },
] as const;

function FooterColumn({
  title,
  children,
}: {
  title: string;
  children: ReactNode;
}) {
  return (
    <section className="sf-footer-column">
      <h2 className="sf-footer-title">{title}</h2>
      <div className="sf-footer-card">{children}</div>
    </section>
  );
}

export function SiteFooter() {
  const site = useSite();
  const startup = useStartup();
  const year = new Date().getFullYear();
  const name = site.data?.name || 'Starveil';

  return (
    <footer className="sf-site-footer">
      <img src={footerArt} alt="" aria-hidden loading="lazy" decoding="async" className="sf-footer-art" />
      <div className="page-shell">
        <div className="sf-footer-quick">
          <FooterColumn title="影视分类">
            {CATEGORY_LINKS.map((item) => (
              <Link key={item.label} to={item.to} className="sf-footer-item">
                <item.icon className="sf-footer-icon" weight="duotone" aria-hidden />
                <span>{item.label}</span>
              </Link>
            ))}
          </FooterColumn>

          <FooterColumn title="内容推荐">
            {RECOMMEND_LINKS.map((item) => (
              <Link key={item.label} to={item.to} search={item.search} className="sf-footer-item">
                <item.icon className="sf-footer-icon" weight="duotone" aria-hidden />
                <span>{item.label}</span>
              </Link>
            ))}
          </FooterColumn>

          <FooterColumn title="用户中心">
            {USER_LINKS.map((item) => (
              <Link key={item.label} to={item.to} className="sf-footer-item">
                <item.icon className="sf-footer-icon" weight="duotone" aria-hidden />
                <span>{item.label}</span>
              </Link>
            ))}
          </FooterColumn>
        </div>

        <div className="sf-footer-bottom">
          <nav className="sf-footer-help" aria-label="帮助链接">
            {HELP_LINKS.map((item, index) => {
              const configured = 'configured' in item ? startup.data?.[item.configured] ?? '' : '';
              const href = safeExternalHref(configured);
              const search = 'search' in item ? item.search : undefined;
              return (
                <Fragment key={`${item.label}-${index}`}>
                  {index > 0 ? <span className="sf-footer-separator" aria-hidden>|</span> : null}
                  {href ? (
                    <a href={href} className="sf-footer-help-link" target="_blank" rel="noopener noreferrer">
                      {item.label}
                    </a>
                  ) : (
                    <Link to={item.to} search={search} className="sf-footer-help-link">
                      {item.label}
                    </Link>
                  )}
                </Fragment>
              );
            })}
          </nav>

          <p className="sf-footer-copy">
            © {year} {name} · {site.data?.icp || 'All rights reserved.'}
          </p>
        </div>
      </div>
    </footer>
  );
}
