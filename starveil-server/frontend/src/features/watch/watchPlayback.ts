import type { Startup } from '@/shared/api/types';
import type { WatchStandbyInfo } from './WatchStandby';

/**
 * 读取后台「进播放自动播放」总开关（`app_detail_autoplay`）。
 *
 * 与 Android `StartupMapper` 同口径：显式 `"0"` / `"false"` 关闭，
 * `"1"` 或旧后端缺省字段一律按开启处理。
 */
export function isDetailAutoplayEnabled(startup?: Pick<Startup, 'app_detail_autoplay'> | null): boolean {
  const raw = startup?.app_detail_autoplay?.trim().toLowerCase();
  if (!raw) return true;
  return raw !== '0' && raw !== 'false';
}

/** 秒数格式化为播放器时钟（`MM:SS` 或 `H:MM:SS`）。 */
export function formatClockTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '00:00';
  const total = Math.floor(seconds);
  const hours = Math.floor(total / 3600);
  const mins = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  const pad = (n: number) => String(n).padStart(2, '0');
  return hours > 0 ? `${hours}:${pad(mins)}:${pad(secs)}` : `${pad(mins)}:${pad(secs)}`;
}

type StandbyInput = {
  title: string;
  episodeTitle?: string;
  sourceLabel?: string;
  year?: string;
  area?: string;
  resumeSec?: number;
};

/** 组装播放页待播态展示信息（不传海报图，避免画面里堆裁切封面）。 */
export function buildPlayerStandby(input: StandbyInput): WatchStandbyInfo {
  const kicker = [input.sourceLabel?.trim(), input.episodeTitle?.trim()].filter(Boolean).join(' · ');
  const meta = [input.year?.trim(), input.area?.trim()].filter((v): v is string => Boolean(v));
  const resume = input.resumeSec && Number.isFinite(input.resumeSec) && input.resumeSec >= 1 ? input.resumeSec : 0;
  return {
    title: input.title.trim() || '待播影片',
    kicker: kicker || '正片就绪',
    meta,
    resumeLabel: resume > 0 ? formatClockTime(resume) : undefined,
  };
}
