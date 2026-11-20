import { useState } from 'react';
import { ArrowUpRight } from '@phosphor-icons/react';
import type { HomeLink } from '@/shared/api/types';
import { linkHref } from '@/shared/lib/format';
import { SectionHeader } from '@/shared/ui/SectionHeader';

function QuickLinkCard({ link }: { link: HomeLink }) {
  const [broken, setBroken] = useState(false);
  const showImage = Boolean(link.bg) && !broken;

  return (
    <a
      href={linkHref(link)}
      className="group relative isolate flex h-28 flex-col justify-end overflow-hidden rounded-card border border-ink-700 bg-gradient-to-br from-ink-700 via-ink-800 to-ink-950 p-4 transition hover:border-aqua/60"
    >
      {showImage ? (
        <img
          src={link.bg}
          alt=""
          loading="lazy"
          onError={() => setBroken(true)}
          className="absolute inset-0 -z-20 size-full object-cover opacity-70 transition duration-500 group-hover:scale-105 group-hover:opacity-90"
        />
      ) : null}
      <div className="absolute inset-0 -z-10 bg-gradient-to-t from-void via-void/55 to-transparent" />
      <ArrowUpRight className="absolute right-3 top-3 size-4 text-onimage-faint transition group-hover:text-aqua" aria-hidden />
      <p className="text-body font-semibold text-onimage">{link.title}</p>
      {link.subtitle ? (
        <p className="mt-0.5 line-clamp-1 text-micro text-onimage-faint">{link.subtitle}</p>
      ) : null}
    </a>
  );
}

export function QuickLinks({ links }: { links: HomeLink[] }) {
  if (links.length === 0) return null;
  return (
    <section className="mx-auto w-full max-w-7xl px-page">
      <SectionHeader title="快捷入口" subtitle="按你的习惯，直接抵达" />
      <div className="grid grid-cols-2 gap-gutter md:grid-cols-4">
        {links.map((link) => (
          <QuickLinkCard key={`${link.title}-${link.target_id}-${link.url}`} link={link} />
        ))}
      </div>
    </section>
  );
}
