import { useEffect, useRef, useState } from 'react';
import QRCode from 'qrcode';
import { AndroidLogo, AppleLogo, DeviceMobileSpeaker, QrCode } from '@phosphor-icons/react';
import { useSite } from '@/shared/api/config';
import { resolveAppDownloadUrl } from './appDownload';

const HOVER_CLOSE_DELAY_MS = 140;

/**
 * 顶栏 App 下载入口：悬浮或点击手机图标展开极简下载浮层。
 *
 * 视觉遵循全站「无边框、按明度与留白分层」的影院克制风格：
 * Android 由后台 `app_download_android_url` 生成二维码（缺省则提示未配置），
 * iOS 在底部状态栏标明「计划中」。
 */
export function HeaderAppDownload() {
  const site = useSite();
  const [hoverOpen, setHoverOpen] = useState(false);
  const [clickOpen, setClickOpen] = useState(false);
  const [qrSrc, setQrSrc] = useState('');
  const [qrFailed, setQrFailed] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const closeTimerRef = useRef<number | null>(null);

  const open = hoverOpen || clickOpen;
  const origin = typeof window !== 'undefined' ? window.location.origin : '';
  const downloadUrl = resolveAppDownloadUrl(site.data?.app_download_android_url ?? '', origin);

  const clearCloseTimer = () => {
    if (closeTimerRef.current !== null) {
      window.clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  };

  useEffect(() => clearCloseTimer, []);

  useEffect(() => {
    if (!downloadUrl) {
      setQrSrc('');
      setQrFailed(false);
      return;
    }
    let active = true;
    setQrFailed(false);
    QRCode.toDataURL(downloadUrl, {
      width: 240,
      margin: 1,
      errorCorrectionLevel: 'M',
    })
      .then((dataUrl) => {
        if (active) setQrSrc(dataUrl);
      })
      .catch(() => {
        if (active) {
          setQrSrc('');
          setQrFailed(true);
        }
      });
    return () => {
      active = false;
    };
  }, [downloadUrl]);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setHoverOpen(false);
        setClickOpen(false);
      }
    };
    const onPointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) {
        setHoverOpen(false);
        setClickOpen(false);
      }
    };
    window.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointerDown);
    return () => {
      window.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointerDown);
    };
  }, [open]);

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
          <section className="header-app-stage" aria-label="Android 下载">
            {downloadUrl ? (
              <>
                <div className="header-app-qr-frame">
                  {qrSrc ? (
                    <img src={qrSrc} alt="Android App 下载二维码" className="header-app-qr-image" />
                  ) : (
                    <div className="header-app-qr-placeholder">
                      <QrCode className="size-6" aria-hidden />
                      <span>{qrFailed ? '生成失败' : '生成中…'}</span>
                    </div>
                  )}
                </div>
                <p className="header-app-title">
                  <AndroidLogo className="size-3.5" weight="fill" aria-hidden />
                  <span>Android 扫码下载</span>
                </p>
                <a
                  href={downloadUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="header-app-link"
                >
                  直接获取安装包 ↗
                </a>
              </>
            ) : (
              <>
                <div className="header-app-empty-frame">
                  <QrCode className="size-7 text-tertiary" aria-hidden />
                </div>
                <p className="header-app-title">
                  <AndroidLogo className="size-3.5 text-tertiary" weight="fill" aria-hidden />
                  <span>Android 暂未配置</span>
                </p>
                <p className="header-app-sub">请在后台站点设置填写下载链接</p>
              </>
            )}
          </section>

          <div className="header-app-divider" aria-hidden />

          <section className="header-app-ios" aria-label="iOS 状态">
            <span className="header-app-ios-label">
              <AppleLogo className="size-3.5" weight="fill" aria-hidden />
              <span>iOS 客户端</span>
            </span>
            <span className="header-app-ios-state">计划中</span>
          </section>
        </div>
      ) : null}
    </div>
  );
}
