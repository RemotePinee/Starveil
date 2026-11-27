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

/**
 * 网页端播不了、只能去 App 的两种情形。
 *
 * - shortplay：短剧分类（按后台配置判定）。产品要求短剧一律引导到 App，
 *   哪怕其中某些线路在网页其实能播，也不在这里开先例。
 * - hongguo：红果加密源，App 端才有解密器，浏览器直接播只会黑屏/一直转圈。
 */
export function NeedsApp({ name, kind = 'hongguo' }: { name: string; kind?: 'hongguo' | 'shortplay' }) {
  const title = kind === 'shortplay' ? '短剧请在 App 观看' : '这条线路需要 App 播放';
  const hint = kind === 'shortplay'
    ? `短剧只在 Starveil App 内播放。请打开 App 搜索「${name}」继续观看。`
    : `红果片源在 App 端解密播放，网页播放器不支持。请打开 Starveil App，搜索片名「${name}」继续观看。`;
  return (
    <div className="grid size-full place-items-center px-6 text-center">
      <div className="max-w-md">
        <span className="mx-auto grid size-14 place-items-center rounded-pill bg-accent-soft text-accent">
          <DeviceMobile className="size-6" aria-hidden />
        </span>
        <p className="mt-4 text-title font-medium text-primary">{title}</p>
        <p className="mt-2 text-kicker leading-6 text-secondary">{hint}</p>
        <p className="mt-4 text-micro text-tertiary">同一账号的收藏与进度在 App 上会接着走。</p>
      </div>
    </div>
  );
}
