import { useEffect, useState } from 'react';
import { AndroidLogo, AppleLogo, ArrowUpRight, Check, Copy, DeviceMobile, QrCode } from '@phosphor-icons/react';
import { useSite } from '@/shared/api/config';
import { resolveAppDownloadUrl } from '@/shared/layout/appDownload';

type Platform = 'android' | 'ios';
type QrState = { src: string; failed: boolean };

function useShortPlayQr(url: string): QrState {
  const [state, setState] = useState<QrState>({ src: '', failed: false });

  useEffect(() => {
    if (!url) {
      setState({ src: '', failed: false });
      return;
    }
    let active = true;
    setState((prev) => ({ src: prev.src, failed: false }));
    void import('qrcode')
      .then(({ default: QRCode }) =>
        QRCode.toDataURL(url, {
          width: 280,
          margin: 1,
          errorCorrectionLevel: 'M',
        }),
      )
      .then((src) => {
        if (active) setState({ src, failed: false });
      })
      .catch(() => {
        if (active) setState({ src: '', failed: true });
      });
    return () => {
      active = false;
    };
  }, [url]);

  return state;
}

type Props = {
  dockRef: React.RefObject<HTMLElement | null>;
  vodName: string;
  selectedEpisodeLabel?: string;
  spotlightNonce: number;
  copiedTitle: boolean;
  onCopyTitle: () => void;
};

/**
 * 短剧展示页「App 竖屏专享」承接坞：
 * 复用后台站点设置 / 版本下发中的 Android 与 iOS 下载地址（与顶栏 App 入口同源）；
 * 通过命名网格区（head / qr / copy / actions）自适应宽屏竖卡、中屏横幅与手机竖卡。
 */
export function ShortPlayAppDock({
  dockRef,
  vodName,
  selectedEpisodeLabel,
  spotlightNonce,
  copiedTitle,
  onCopyTitle,
}: Props) {
  const site = useSite();
  const [platform, setPlatform] = useState<Platform>('android');
  const [pulsing, setPulsing] = useState(false);

  const origin = typeof window !== 'undefined' ? window.location.origin : '';
  const androidUrl = resolveAppDownloadUrl(site.data?.app_download_android_url ?? '', origin);
  const iosUrl = resolveAppDownloadUrl(site.data?.app_download_ios_url ?? '', origin);

  useEffect(() => {
    if (!androidUrl && iosUrl) setPlatform('ios');
  }, [androidUrl, iosUrl]);

  useEffect(() => {
    if (spotlightNonce <= 0) return;
    setPulsing(true);
    const timer = window.setTimeout(() => setPulsing(false), 680);
    return () => window.clearTimeout(timer);
  }, [spotlightNonce]);

  const isIos = platform === 'ios';
  const activeUrl = isIos ? iosUrl : androidUrl;
  const qr = useShortPlayQr(activeUrl);

  return (
    <aside
      ref={dockRef}
      aria-label="App 竖屏观看指引"
      className={`sp-app-dock${pulsing ? ' is-spotlight' : ''}`}
    >
      <div className="sp-dock-head">
        <span className="inline-flex items-center gap-1.5 text-kicker font-medium text-primary">
          <DeviceMobile className="size-4 text-accent" weight="fill" aria-hidden />
          App 竖屏专享
        </span>
        <div className="inline-flex shrink-0 rounded-control bg-raised p-0.5" role="tablist" aria-label="客户端平台">
          <button
            type="button"
            role="tab"
            aria-selected={!isIos}
            onClick={() => setPlatform('android')}
            className={`inline-flex h-6 items-center gap-1 rounded-control px-2 text-micro transition-colors ${
              !isIos ? 'bg-selected font-medium text-on-selected' : 'text-tertiary hover:text-primary'
            }`}
          >
            <AndroidLogo className="size-3" weight="fill" aria-hidden />
            Android
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={isIos}
            onClick={() => setPlatform('ios')}
            className={`inline-flex h-6 items-center gap-1 rounded-control px-2 text-micro transition-colors ${
              isIos ? 'bg-selected font-medium text-on-selected' : 'text-tertiary hover:text-primary'
            }`}
          >
            <AppleLogo className="size-3" weight="fill" aria-hidden />
            iOS
          </button>
        </div>
      </div>

      <div className={`sp-qr-box sp-dock-qr${activeUrl ? '' : ' is-empty'}`}>
        {activeUrl ? (
          qr.src ? (
            <>
              <img
                src={qr.src}
                alt={isIos ? 'iOS 客户端下载二维码' : 'Android 客户端下载二维码'}
                className="size-full bg-transparent object-contain"
              />
              <span className="sp-qr-badge" aria-hidden>
                {isIos ? <AppleLogo className="size-4" weight="fill" /> : <AndroidLogo className="size-4" weight="fill" />}
              </span>
            </>
          ) : (
            <div className="flex flex-col items-center gap-1.5 text-micro text-tertiary">
              <QrCode className="size-7" aria-hidden />
              <span>{qr.failed ? '生成失败' : '生成中…'}</span>
            </div>
          )
        ) : (
          <div className="flex flex-col items-center gap-2 px-3 text-center text-micro text-tertiary">
            {isIos ? <AppleLogo className="size-7" weight="duotone" aria-hidden /> : <AndroidLogo className="size-7" weight="duotone" aria-hidden />}
            <span>{isIos ? 'iOS 暂未配置' : 'Android 暂未配置'}</span>
          </div>
        )}
      </div>

      <div className="sp-dock-copy">
        <p className="truncate text-kicker font-medium text-primary">
          {selectedEpisodeLabel ? `已选 ${selectedEpisodeLabel} · 前往 App 续看` : '扫码打开 Starveil App 看全集'}
        </p>
        <p className="mt-1 line-clamp-2 text-micro leading-5 text-tertiary" title={`收藏本剧或复制片名「${vodName}」，在 App 内竖屏连播。`}>
          短剧支持竖屏手势连播；收藏本剧或复制片名「{vodName}」即可直达。
        </p>
      </div>

      <div className="sp-dock-actions">
        {activeUrl ? (
          <a
            href={activeUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex h-8 shrink-0 items-center gap-1 rounded-control bg-primary px-3 text-micro font-semibold text-canvas transition-opacity hover:opacity-90"
          >
            <span>{isIos ? '获取 iOS 版' : '获取 APK'}</span>
            <ArrowUpRight className="size-3.5" weight="bold" aria-hidden />
          </a>
        ) : null}
        <button
          type="button"
          onClick={onCopyTitle}
          className="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-control bg-raised px-3 text-micro text-secondary transition-colors hover:bg-overlay hover:text-primary"
        >
          {copiedTitle ? <Check className="size-3.5 text-accent" aria-hidden /> : <Copy className="size-3.5" aria-hidden />}
          <span>{copiedTitle ? '已复制片名' : '复制片名'}</span>
        </button>
      </div>
    </aside>
  );
}
