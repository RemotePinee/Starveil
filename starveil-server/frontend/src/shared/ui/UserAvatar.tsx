import { useEffect, useState } from 'react';
import defaultAvatar from '@/assets/default-avatar.webp';
import { cn } from '@/shared/lib/cn';

type Props = {
  src?: string;
  alt?: string;
  className?: string;
};

/** 没设置头像、或远程头像加载失败时，统一走 App/Web 共用的默认头像。 */
export function UserAvatar({ src, alt = '', className }: Props) {
  const [broken, setBroken] = useState(false);

  useEffect(() => {
    setBroken(false);
  }, [src]);

  return (
    <img
      src={src && !broken ? src : defaultAvatar}
      alt={alt}
      loading="lazy"
      onError={() => setBroken(true)}
      className={cn('shrink-0 rounded-full object-cover', className)}
    />
  );
}
