import type XgPlayer from 'xgplayer';
import type { PlayerController, PlayerDanmaku } from './types';

export type DanmuApi = {
  updateComments?: (comments: unknown[], clear?: boolean) => void;
  sendComment?: (comment: unknown) => void;
  isOpen?: boolean;
  start?: () => void;
  stop?: () => void;
  setArea?: (area: { start: number; end: number }) => void;
  setOpacity?: (opacity: number) => void;
  setAllDuration?: (mode: string, duration: number) => void;
  hideMode?: (mode: string) => void;
  showMode?: (mode: string) => void;
};

/** XGPlayer 的 danmu 插件在运行时挂到实例上，官方类型没有声明。 */
export function getDanmu(player: XgPlayer | null): DanmuApi | undefined {
  return (player as (XgPlayer & { danmu?: DanmuApi }) | null)?.danmu;
}

/** 后端弹幕 → XGPlayer danmu.js 的评论格式。 */
export function toComments(list: PlayerDanmaku[]) {
  return list.map((item, index) => ({
    id: `${index}-${item.time}`,
    start: Math.max(0, Math.round(item.time * 1000)),
    txt: item.text,
    mode: item.mode === 1 ? 'top' : item.mode === 2 ? 'bottom' : 'scroll',
    style: item.color ? { color: item.color } : undefined,
  }));
}

export function createController(player: XgPlayer): PlayerController {
  return {
    sendDanmaku: (text, mode, color) => {
      getDanmu(player)?.sendComment?.({
        id: `local-${Date.now()}`,
        start: Math.round(player.currentTime * 1000),
        txt: text,
        mode: mode === 1 ? 'top' : mode === 2 ? 'bottom' : 'scroll',
        style: color ? { color } : undefined,
      });
    },
    toggleDanmaku: () => {
      const danmu = getDanmu(player);
      if (danmu?.isOpen) danmu.stop?.();
      else danmu?.start?.();
    },
    setDanmakuOpacity: (opacity) => getDanmu(player)?.setOpacity?.(opacity),
    setDanmakuArea: (area) => getDanmu(player)?.setArea?.(area),
    setDanmakuSpeed: (duration) => {
      const danmu = getDanmu(player);
      danmu?.setAllDuration?.('scroll', duration);
      danmu?.setAllDuration?.('top', duration);
      danmu?.setAllDuration?.('bottom', duration);
    },
    setDanmakuMask: (mode, hidden) => {
      const danmu = getDanmu(player);
      if (hidden) danmu?.hideMode?.(mode);
      else danmu?.showMode?.(mode);
    },
    play: () => {
      if (player.muted) player.volume = 0;
      return player.play?.();
    },
    pause: () => {
      player.pause?.();
    },
    toggle: () => {
      if (player.paused) void player.play?.();
      else player.pause?.();
    },
    seek: (seconds) => {
      const total = Number(player.duration) || 0;
      const next = Math.max(0, Math.min(seconds, total || seconds));
      if (next >= 0) player.currentTime = next;
    },
    setMuted: (next) => {
      player.muted = next;
      player.volume = next ? 0 : 0.7;
    },
    switchUrl: (url) => {
      player.switchURL?.(url);
    },
    state: () => ({
      time: Number(player.currentTime) || 0,
      duration: Number(player.duration) || 0,
      paused: Boolean(player.paused),
      muted: Boolean(player.muted) || Number(player.volume) === 0,
    }),
  };
}
