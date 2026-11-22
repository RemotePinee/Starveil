import { Link } from '@tanstack/react-router';
import { DeviceMobile, FilmSlate } from '@phosphor-icons/react';
import { vodHref } from '@/shared/lib/format';
import { buttonClass } from '@/shared/ui/Button';

/** 解析线路缺少 parse_url：不塞空 iframe，直接给返回详情的出口。 */
export function ParseUnavailable({ vodId }: { vodId: number }) {
  return (
    <div className="grid size-full place-items-center px-6 text-center">
      <div className="max-w-md">
        <span className="mx-auto grid size-14 place-items-center rounded-pill bg-raised text-tertiary">
          <FilmSlate className="size-6" aria-hidden />
        </span>
        <p className="mt-4 text-body text-primary">这条线路缺少解析地址，暂时无法播放。</p>
        <Link to={vodHref(vodId)} className={buttonClass('secondary', 'md', 'mt-5')}>
          返回详情
        </Link>
      </div>
    </div>
  );
}

/** 红果加密源只能由 App 解密，Web 明确说明而不是丢给播放器黑屏。 */
export function NeedsApp({ name }: { name: string }) {
  return (
    <div className="grid size-full place-items-center px-6 text-center">
      <div className="max-w-md">
        <span className="mx-auto grid size-14 place-items-center rounded-pill bg-accent-soft text-accent">
          <DeviceMobile className="size-6" aria-hidden />
        </span>
        <p className="mt-4 text-title font-medium text-primary">这条线路需要 App 播放</p>
        <p className="mt-2 text-kicker leading-6 text-secondary">
          红果片源在 App 端解密播放，网页播放器不支持。请打开 Starveil App，搜索片名「{name}」继续观看。
        </p>
        <p className="mt-4 text-micro text-tertiary">同一账号的收藏与进度在 App 上会接着走。</p>
      </div>
    </div>
  );
}
