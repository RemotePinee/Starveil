/**
 * 图标：内联 SVG，不引第三方图标库。
 * 只用描边（stroke），与"细线图标 + 文字"的约定一致。
 */
import type { ReactElement } from 'react';

type IconProps = { className?: string };

function base(className?: string) {
  return {
    className,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.6,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true,
  };
}

export function IconGrid({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <rect x="3" y="3" width="7" height="7" rx="1.5" />
      <rect x="14" y="3" width="7" height="7" rx="1.5" />
      <rect x="3" y="14" width="7" height="7" rx="1.5" />
      <rect x="14" y="14" width="7" height="7" rx="1.5" />
    </svg>
  );
}

export function IconHome({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <path d="M4 11l8-7 8 7" />
      <path d="M6 10v9h12v-9" />
    </svg>
  );
}

export function IconFilm({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <rect x="3" y="5" width="18" height="14" rx="2" />
      <path d="M7 5v14M17 5v14M3 12h18" />
    </svg>
  );
}

export function IconTag({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <path d="M4 4h8l8 8-8 8-8-8z" />
      <circle cx="8.5" cy="8.5" r="1.2" />
    </svg>
  );
}

export function IconRadio({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <circle cx="12" cy="12" r="2.5" />
      <path d="M6.5 6.5a7.5 7.5 0 000 11M17.5 6.5a7.5 7.5 0 010 11" />
    </svg>
  );
}

export function IconBell({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <path d="M6 9a6 6 0 1112 0v4l2 3H4l2-3z" />
      <path d="M10 19a2 2 0 004 0" />
    </svg>
  );
}

export function IconUpload({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <path d="M12 16V4M8 8l4-4 4 4" />
      <path d="M4 16v3h16v-3" />
    </svg>
  );
}

export function IconReceipt({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <path d="M6 3h12v18l-3-2-3 2-3-2-3 2z" />
      <path d="M9 8h6M9 12h6" />
    </svg>
  );
}

export function IconWallet({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <rect x="3" y="6" width="18" height="12" rx="2" />
      <path d="M3 10h18M16 14h2" />
    </svg>
  );
}

export function IconUser({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <circle cx="12" cy="8" r="3.5" />
      <path d="M5 20c1.5-3.5 4-5 7-5s5.5 1.5 7 5" />
    </svg>
  );
}

export function IconSliders({ className }: IconProps) {
  return (
    <svg {...base(className)}>
      <path d="M4 7h16M4 12h16M4 17h16" />
      <circle cx="9" cy="7" r="2" />
      <circle cx="15" cy="12" r="2" />
      <circle cx="8" cy="17" r="2" />
    </svg>
  );
}

/** 路径 → 图标：NAV 里的每一项按 to 取。 */
export const NAV_ICONS: Record<string, (p: IconProps) => ReactElement> = {
  '/': IconGrid,
  '/home': IconHome,
  '/content': IconFilm,
  '/topics': IconTag,
  '/live': IconRadio,
  '/push': IconBell,
  '/release': IconUpload,
  '/orders': IconReceipt,
  '/withdraw': IconWallet,
  '/users': IconUser,
  '/settings': IconSliders,
};
