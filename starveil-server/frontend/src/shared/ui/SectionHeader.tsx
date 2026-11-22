import { Link } from '@tanstack/react-router';
import { ArrowRight } from '@phosphor-icons/react';

type Props = {
  title: string;
  subtitle?: string;
  to?: '/' | '/rank' | '/filter' | '/topic' | '/live' | '/me/history';
  linkLabel?: string;
  index?: string;
  className?: string;
};

/** 区块标题：22px 标题 + 可选说明/更多，版面与参考站一致。 */
export function SectionHeader({ title, subtitle, to, linkLabel = '更多', className }: Props) {
  return (
    <div className={className ?? 'sf-section-head'}>
      <div className="min-w-0">
        <h2 className="sf-section-title">{title}</h2>
        {subtitle ? <p className="sf-section-sub">{subtitle}</p> : null}
      </div>
      {to ? (
        <Link to={to} className="sf-section-more">
          {linkLabel}
          <ArrowRight className="size-3.5" aria-hidden />
        </Link>
      ) : null}
    </div>
  );
}
