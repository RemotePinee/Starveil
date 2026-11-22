import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ArrowUpRight } from '@phosphor-icons/react';
import type { HomeLink } from '@/shared/api/types';
import { linkHref } from '@/shared/lib/format';

function QuickLinkCard({ link }: { link: HomeLink }) {
  const [broken, setBroken] = useState(false);
  const navigate = useNavigate();
  const showImage = Boolean(link.bg) && !broken;
  const href = linkHref(link);
  const internal = href.startsWith('/');

  return (
    <a
      href={href}
      onClick={
        internal
          ? (event) => {
              event.preventDefault();
              void navigate({ href });
            }
          : undefined
      }
      className="group relative isolate flex aspect-video min-w-0 flex-col justify-end overflow-hidden rounded-poster bg-cinema p-4 text-onimage transition-transform duration-300 hover:-translate-y-1"
    >
      {showImage ? (
        <img
          src={link.bg}
          alt=""
          loading="lazy"
          onError={() => setBroken(true)}
          className="absolute inset-0 -z-20 size-full object-cover transition-transform duration-500 group-hover:scale-105"
        />
      ) : (
        <div
          aria-hidden
          className="absolute inset-0 -z-20 bg-[radial-gradient(circle_at_76%_16%,var(--color-accent-soft),transparent_54%),linear-gradient(140deg,var(--color-cinema-overlay),var(--color-cinema))]"
        />
      )}
      <div className="absolute inset-0 -z-10 bg-gradient-to-t from-cinema/92 via-cinema/24 to-transparent" />
      <ArrowUpRight className="absolute right-3.5 top-3.5 size-4 opacity-80" aria-hidden />
      <p className="text-title font-semibold leading-tight">{link.title}</p>
      {link.subtitle ? <p className="mt-1 line-clamp-1 text-micro text-onimage-soft">{link.subtitle}</p> : null}
    </a>
  );
}

export function QuickLinks({ links }: { links: HomeLink[] }) {
  if (links.length === 0) return null;
  return (
    <section className="sf-section page-shell">
      <div className="grid grid-cols-2 gap-5 lg:grid-cols-4">
        {links.slice(0, 4).map((link) => (
          <QuickLinkCard key={`${link.title}-${link.target_id}-${link.url}`} link={link} />
        ))}
      </div>
    </section>
  );
}
