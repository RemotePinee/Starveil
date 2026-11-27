import { useCallback, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ArrowUpRight } from '@phosphor-icons/react';
import type { HomeLink } from '@/shared/api/types';
import { linkHref } from '@/shared/lib/format';
import { useCoverImage } from '@/shared/lib/useCoverImage';

function QuickLinkCard({ link, keyId, onBroken }: { link: HomeLink; keyId: string; onBroken: (key: string) => void }) {
  const navigate = useNavigate();
  const { imgRef, showImage, onError, onLoad } = useCoverImage(link.bg, undefined, () => onBroken(keyId));
  if (!showImage) return null;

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
      <img
        ref={imgRef}
        src={link.bg}
        alt=""
        loading="lazy"
        decoding="async"
        onLoad={onLoad}
        onError={onError}
        className="absolute inset-0 -z-20 size-full object-cover transition-transform duration-500 group-hover:scale-105"
      />
      <div className="absolute inset-0 -z-10 bg-gradient-to-t from-cinema/92 via-cinema/24 to-transparent" />
      <ArrowUpRight className="absolute right-3.5 top-3.5 size-4 opacity-80" aria-hidden />
      <p className="text-title font-semibold leading-tight">{link.title}</p>
      {link.subtitle ? <p className="mt-1 line-clamp-1 text-micro text-onimage-soft">{link.subtitle}</p> : null}
    </a>
  );
}

export function QuickLinks({ links }: { links: HomeLink[] }) {
  const [brokenKeys, setBrokenKeys] = useState<string[]>([]);
  const markBroken = useCallback((key: string) => {
    setBrokenKeys((prev) => (prev.includes(key) ? prev : [...prev, key]));
  }, []);

  const visible = links
    .slice(0, 4)
    .map((link) => ({ link, key: `${link.title}-${link.target_id}-${link.url}` }))
    .filter((entry) => Boolean(entry.link.bg) && !brokenKeys.includes(entry.key));
  if (visible.length === 0) return null;

  return (
    <section className="sf-section page-shell">
      <div className="grid grid-cols-2 gap-5 lg:grid-cols-4">
        {visible.map((entry) => (
          <QuickLinkCard key={entry.key} link={entry.link} keyId={entry.key} onBroken={markBroken} />
        ))}
      </div>
    </section>
  );
}
