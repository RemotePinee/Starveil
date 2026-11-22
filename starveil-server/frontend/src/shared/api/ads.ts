import { api } from './client';

/** 直投激励视频：会话 → 进度 → 核销，顺序不能变。 */
export type AdSession = {
  token: string;
  seconds: number;
  video_url: string;
};

export const startAdSession = (vodId: number, episodeNumber: number) =>
  api.post<AdSession>('v1.ad/session', {
    vod_id: vodId,
    episode_number: episodeNumber,
    slot: 'sdk_excitation',
  });

export const reportAdProgress = (token: string, positionSec: number) =>
  api.post<{ ok: number }>('v1.ad/progress', {
    token,
    position: Math.max(0, Math.floor(positionSec)),
  });

export const completeAd = (token: string) =>
  api.post<{ unlocked: number }>('v1.ad/complete', { token });
