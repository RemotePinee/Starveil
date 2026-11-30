import { useEffect, useState } from 'react';
import { Sparkle } from '@phosphor-icons/react';
import { useRouterState } from '@tanstack/react-router';
import { useAssistant } from './AssistantProvider';
import './assistant.css';

/**
 * C 端右下悬浮入口（FAB）。
 *
 * 遮挡处理（运维拍板的 b + c）：
 * - 播放页：FAB 上移到控制条上方（bottom 96px），不压音量/全屏/画中画；
 * - 真全屏（document.fullscreenElement）或播放器容器高度 ≥ 视口 90%（网页全屏）时隐藏；
 * - 用 ResizeObserver 监听播放器容器，回调里 rAF 合并抖动，避免滚动时闪烁。
 *
 * 移动端：bottom 加 env(safe-area-inset-bottom)。
 * 面板用 lazy 加载：FAB 极薄进主包，pointerenter/focus 时预热模块。
 */

const PANEL_IMPORT = () => import('./AssistantPanel');

/** 播放页路由前缀；用于判断是否需要上移。 */
const WATCH_PREFIX = '/watch';

export function AssistantFab() {
  const { open, openAssistant } = useAssistant();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const [hidden, setHidden] = useState(false);

  const onWatchPage = pathname.startsWith(WATCH_PREFIX);

  // 预热面板模块：hover/focus 时拉 chunk，首次点击几乎无延迟
  const prefetch = () => void PANEL_IMPORT();

  useEffect(() => {
    if (!onWatchPage) {
      setHidden(false);
      return;
    }

    let raf = 0;
    const evaluate = () => {
      cancelAnimationFrame(raf);
      // rAF 合并：ResizeObserver 在滚动/布局抖动时会连续触发
      raf = requestAnimationFrame(() => {
        const fullscreen = Boolean(document.fullscreenElement);
        const player = document.querySelector<HTMLElement>('.watch-stage');
        const nearlyFullViewport = player
          ? player.getBoundingClientRect().height >= window.innerHeight * 0.9
          : false;
        setHidden(fullscreen || nearlyFullViewport);
      });
    };

    evaluate();
    document.addEventListener('fullscreenchange', evaluate);

    const player = document.querySelector<HTMLElement>('.watch-stage');
    const observer = player ? new ResizeObserver(evaluate) : null;
    observer?.observe(player!);

    return () => {
      cancelAnimationFrame(raf);
      document.removeEventListener('fullscreenchange', evaluate);
      observer?.disconnect();
    };
  }, [onWatchPage]);

  if (open || hidden) return null;

  return (
    <button
      type="button"
      onClick={openAssistant}
      onPointerEnter={prefetch}
      onFocus={prefetch}
      aria-label="AI 找片"
      className={`assistant-fab pressable fixed right-4 z-[900] grid size-14 place-items-center rounded-full bg-accent text-on-accent shadow-[var(--sf-shadow-card)] transition-transform hover:scale-105 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent md:right-6 ${
        onWatchPage ? 'assistant-fab-watch' : 'assistant-fab-default'
      }`}
    >
      <Sparkle className="size-6" aria-hidden />
    </button>
  );
}
