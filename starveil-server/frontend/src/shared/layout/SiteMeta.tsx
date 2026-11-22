import { useEffect } from 'react';
import { useSite } from '@/shared/api/config';

function setMeta(name: string, content: string) {
  let tag = document.head.querySelector<HTMLMetaElement>(`meta[name="${name}"]`);
  if (!content) {
    tag?.remove();
    return;
  }
  if (!tag) {
    tag = document.createElement('meta');
    tag.name = name;
    document.head.appendChild(tag);
  }
  tag.content = content;
}

/** 后台「站点信息（Web）」的 SEO 字段落到 SPA 的 head。 */
export function SiteMeta() {
  const site = useSite();

  useEffect(() => {
    const data = site.data;
    if (!data) return;
    setMeta('description', data.description || '');
    setMeta('keywords', data.keywords || '');
  }, [site.data]);

  return null;
}
