import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { ArrowLeft } from '@phosphor-icons/react';
import { useSite } from '@/shared/api/config';
import { safeExternalHref } from '@/shared/lib/format';
import brandLogo from '@/assets/starveil-mark-transparent.png';
import '@/shared/styles/cinema-auth.css';
import '@/shared/styles/cinema-auth-forms.css';

type Props = {
  title: string;
  lead: string;
  footer?: ReactNode;
  children: ReactNode;
};

/**
 * 认证页：无海报，深色留白 + 居中表单。
 * 背景只保留低对比度光晕和品牌水印，避免大图与卡片堆叠。
 */
export function AuthShell({ title, lead, footer, children }: Props) {
  const site = useSite();
  const name = site.data?.name?.trim() || 'STARVEIL';
  const configuredLogo = safeExternalHref(site.data?.logo || '');
  const logoSrc = configuredLogo || brandLogo;

  return (
    <main className="auth-page">
      <div aria-hidden className="auth-ambient" />
      <header className="auth-top">
        <Link to="/" className="sf-logo" aria-label={`${name} 首页`}>
          {configuredLogo ? (
            <img src={logoSrc} alt={name} className="sf-site-logo" />
          ) : (
            <>
              <span className="sf-logo-mark">
                <img src={brandLogo} alt="" aria-hidden />
              </span>
              <span className="sf-logo-word">{name}</span>
            </>
          )}
        </Link>
        <Link to="/" className="auth-back">
          <ArrowLeft className="size-3.5" aria-hidden />
          返回首页
        </Link>
      </header>

      <div className="auth-center">
        <section className="auth-form-wrap" aria-label="账户表单">
          <h1 className="auth-display">{title}</h1>
          <p className="auth-intro-lead">{lead}</p>
          <div className="auth-panel-form">{children}</div>
          {footer ? <div className="auth-panel-footer">{footer}</div> : null}
        </section>
      </div>

      <footer className="auth-foot">
        <span>© {new Date().getFullYear()} {site.data?.name?.trim() || 'Starveil'}</span>
      </footer>
    </main>
  );
}
