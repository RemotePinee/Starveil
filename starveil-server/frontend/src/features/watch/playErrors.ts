/**
 * 多源同剧归并后的播放错误码（后端 ApiEnvelope.code）。
 *
 * 契约（架构 2026-11-29）：
 * - 4410 line_not_found：sid 在 detail 里查不到（已被合并/拆分冲掉）。
 * - 4411 line_retired：线路已下线（站点关停、源手动停用）。
 * - 4412 episode_not_found：集号在该线路下不存在。
 * - 4413 episode_broken：源站返回了集号但地址已失效。
 *
 * 前两类提示换线路，后两类提示换集或换线路。
 * 共同约束：4411/4413 不共用"重试"——重试不会变好，只会让用户再点一次失败的按钮。
 */
import { ApiError } from '@/shared/api/client';

export const PlayErrorCode = {
  LINE_NOT_FOUND: 4410,
  LINE_RETIRED: 4411,
  EPISODE_NOT_FOUND: 4412,
  EPISODE_BROKEN: 4413,
} as const;

/** 播放地址获取失败的文案；非 44xx 错误走兜底。 */
export function playErrorText(error: unknown): string {
  if (!(error instanceof ApiError)) return '播放地址获取失败';
  switch (error.code) {
    case PlayErrorCode.LINE_NOT_FOUND:
      return '这条线路已不存在，请在右侧换一条线路';
    case PlayErrorCode.LINE_RETIRED:
      return '这条线路已下线，请换一条线路继续观看';
    case PlayErrorCode.EPISODE_NOT_FOUND:
      return '当前线路没有这一集，请换集或换线路';
    case PlayErrorCode.EPISODE_BROKEN:
      return '这一集播放失败，请换集或换线路';
    default:
      return error.message || '播放地址获取失败';
  }
}

/**
 * 是否允许"重新获取"：
 * - 4411/4413 重试无意义，隐藏重试按钮；
 * - 4410/4412 同样是数据形态问题，重试不会自愈，也隐藏；
 * - 其它（网络抖动、后端临时错）保留重试。
 */
export function playRetryable(error: unknown): boolean {
  if (!(error instanceof ApiError)) return true;
  switch (error.code) {
    case PlayErrorCode.LINE_NOT_FOUND:
    case PlayErrorCode.LINE_RETIRED:
    case PlayErrorCode.EPISODE_NOT_FOUND:
    case PlayErrorCode.EPISODE_BROKEN:
      return false;
    default:
      return true;
  }
}
