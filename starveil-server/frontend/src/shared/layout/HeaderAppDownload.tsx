import { useCallback, useEffect, useRef, useState } from 'react';
import { AndroidLogo, AppleLogo, ArrowUpRight, DeviceMobileSpeaker, QrCode } from '@phosphor-icons/react';
import { useSite } from '@/shared/api/config';
import { useDismissable } from '@/shared/lib/useDismissable';
import { resolveAppDownloadUrl } from './appDownload';

const HOVER_CLOSE_DELAY_MS = 150;

type Platform = 'android' | 'ios';

type QrState = { src: string; failed: boolean };

function useQrDataUrl(url: string): QrState {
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
          width: 260,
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

/**
 * 顶栏 App 下载入口：悬浮或点击手机图标展开双端（Android / iOS）3D 翻转二维码浮层。
 *
 * - Android 与 iOS 均支持后台独立配置，留空时由后端自动回落「系统 → 版本下发」最新已发布地址；
 * - 切换平台时二维码卡片以 3D 透视沿 Y 轴顺滑翻转 180°，正反面独立渲染无闪烁。
 */
export function HeaderAppDownload() {
  const site = useSite();
  const [hoverOpen, setHoverOpen] = useState(false);
  const [clickOpen, setClickOpen] = useState(false);
  const [platform, setPlatform] = useState<Platform>('android');
  const userToggledRef = useRef(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const closeTimerRef = useRef<number | null>(null);

  const open = hoverOpen || clickOpen;
  const origin = typeof window !== 'undefined' ? window.location.origin : '';
  const androidUrl = resolveAppDownloadUrl(site.data?.app_download_android_url ?? '', origin);
  const iosUrl = resolveAppDownloadUrl(site.data?.app_download_ios_url ?? '', origin);

  const androidQr = useQrDataUrl(open ? androidUrl : '');
  const iosQr = useQrDataUrl(open ? iosUrl : '');

  // 若仅配置了 iOS 而未配置 Android，默认展示 iOS 面；用户手动切换后不再自动覆盖。
  useEffect(() => {
    if (!userToggledRef.current && !androidUrl && iosUrl) {
      setPlatform('ios');
    }
  }, [androidUrl, iosUrl]);

  const clearCloseTimer = () => {
    if (closeTimerRef.current !== null) {
      window.clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  };

  useEffect(() => clearCloseTimer, []);

  const dismiss = useCallback(() => {
    setHoverOpen(false);
    setClickOpen(false);
  }, []);
  useDismissable({ open, onDismiss: dismiss, refs: [rootRef] });

  const handlePointerEnter = (event: React.PointerEvent<HTMLDivElement>) => {
    if (event.pointerType !== 'mouse') return;
    clearCloseTimer();
    setHoverOpen(true);
  };

  const handleMouseLeave = () => {
    clearCloseTimer();
    closeTimerRef.current = window.setTimeout(() => {
      setHoverOpen(false);
    }, HOVER_CLOSE_DELAY_MS);
  };

  const selectPlatform = (next: Platform) => {
    userToggledRef.current = true;
    setPlatform(next);
  };

  const activeUrl = platform === 'ios' ? iosUrl : androidUrl;
  const isIos = platform === 'ios';

  return (
    <div
      ref={rootRef}
      className={`header-app${open ? ' is-open' : ''}`}
      onPointerEnter={handlePointerEnter}
      onMouseLeave={handleMouseLeave}
    >
      <button
        type="button"
        aria-label="下载 App"
        aria-expanded={open}
        aria-haspopup="dialog"
        className="sf-icon-btn header-app-trigger"
        onClick={() => setClickOpen((prev) => !prev)}
      >
        <DeviceMobileSpeaker className="size-5" aria-hidden />
      </button>

      {open ? (
        <div role="dialog" aria-label="移动端下载" className="header-app-panel">
          <div className="header-app-tabs" role="tablist" aria-label="选择客户端平台" data-active={platform}>
            <span className="header-app-tab-thumb" aria-hidden />
            <button
              type="button"
              role="tab"
              aria-selected={!isIos}
              className={`header-app-tab${!isIos ? ' is-active' : ''}`}
              onClick={() => selectPlatform('android')}
            >
              <AndroidLogo className="size-3.5" weight="fill" aria-hidden />
              <span>Android</span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={isIos}
              className={`header-app-tab${isIos ? ' is-active' : ''}`}
              onClick={() => selectPlatform('ios')}
            >
              <AppleLogo className="size-3.5" weight="fill" aria-hidden />
              <span>iOS</span>
            </button>
          </div>

          <div className="header-app-flip-stage">
            <div className={`header-app-flip-card${isIos ? ' is-flipped' : ''}`}>
              <QrCardFace
                face="front"
                platform="android"
                url={androidUrl}
                qr={androidQr}
              />
              <QrCardFace
                face="back"
                platform="ios"
                url={iosUrl}
                qr={iosQr}
              />
            </div>
          </div>

          <div className="header-app-meta">
            {activeUrl ? (
              <>
                <p className="header-app-title">
                  {isIos ? 'iOS 扫码安装客户端' : 'Android 扫码下载客户端'}
                </p>
                <p className="header-app-sub">
                  {isIos ? '支持 Safari 扫码 · 巨魔 / 自签 / 商店' : '手机相机扫码即可直接下载安装'}
                </p>
                <a
                  href={activeUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="header-app-cta"
                >
                  <span>{isIos ? '直接获取 iOS 安装包' : '直接获取 APK 安装包'}</span>
                  <ArrowUpRight className="size-3.5" weight="bold" aria-hidden />
                </a>
              </>
            ) : (
              <>
                <p className="header-app-title">
                  {isIos ? 'iOS 暂未发布' : 'Android 暂未配置'}
                </p>
                <p className="header-app-sub">
                  请在后台「版本下发」或「站点设置」配置链接
                </p>
              </>
            )}
          </div>
        </div>
      ) : null}
    </div>
  );
}

function QrCardFace({
  face,
  platform,
  url,
  qr,
}: {
  face: 'front' | 'back';
  platform: Platform;
  url: string;
  qr: QrState;
}) {
  const isIos = platform === 'ios';
  return (
    <div className={`header-app-face header-app-face-${face}`}>
      {url ? (
        <div className="header-app-qr-frame">
          {qr.src ? (
            <>
              <img
                src={qr.src}
                alt={isIos ? 'iOS 客户端下载二维码' : 'Android 客户端下载二维码'}
                className="header-app-qr-image"
              />
              <span className="header-app-qr-badge" aria-hidden>
                {isIos ? (
                  <AppleLogo className="size-3.5" weight="fill" />
                ) : (
                  <AndroidLogo className="size-3.5" weight="fill" />
                )}
              </span>
            </>
          ) : (
            <div className="header-app-qr-placeholder">
              <QrCode className="size-6" aria-hidden />
              <span>{qr.failed ? '生成失败' : '生成中…'}</span>
            </div>
          )}
        </div>
      ) : (
        <div className="header-app-empty-frame">
          {isIos ? (
            <AppleLogo className="size-8" weight="duotone" aria-hidden />
          ) : (
            <AndroidLogo className="size-8" weight="duotone" aria-hidden />
          )}
          <span>暂未配置</span>
        </div>
      )}
    </div>
  );
}
