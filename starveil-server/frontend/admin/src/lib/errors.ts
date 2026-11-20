/**
 * 错误 → 运营能看懂的一句话。
 *
 * 后端有一批 handler 直接 `transport.FailMsg(..., err.Error())`，
 * 原文长成 `service: 更新影片失败: mysql: 更新影片失败: sql: ...`。
 * 这类串抛给运营既看不懂又像是前端崩了，所以这里统一按错误码映射；
 * 只有"后端写给人看的校验文案"才原样透出，原文一律留在 console。
 */
import { ApiError, AuthError } from './api';

/** 契约里的业务码（见 internal/domain/apierr）。 */
const CODE_TEXT: Record<number, string> = {
  401: '登录已失效，请重新登录',
  403: '没有权限执行该操作',
  404: '数据不存在或已被删除',
  429: '操作过于频繁，请稍后重试',
  9001: '接口不存在，请确认后台与后端版本一致',
  9500: '服务端异常，请稍后重试',
};

/** Go 侧的包装特征：命中就说明这不是写给人看的文案。 */
const WRAPPED = /(?:^|[\s:])(?:service|mysql|repo|redis|http|json):|sql:|record not found|invalid character|context (?:deadline|canceled)|dial tcp|i\/o timeout|unexpected EOF|connection refused/i;

/**
 * 诊断日志：后端原文不进界面，但排查时要能看见，所以留一个出口。
 * 全站只有这一个函数碰 console，页面与组件里不要再直接 console.*；
 * no-console 因此在这一点定点豁免，而不是整条规则关掉。
 */
function warn(msg: string, err: unknown): void {
  // oxlint-disable-next-line no-console
  console.warn(msg, err);
}

/**
 * errorText 把任意异常转成界面文案。
 *
 * @param fallback 未知错误时的兜底文案（默认「操作失败，请重试」）
 */
export function errorText(err: unknown, fallback = '操作失败，请重试'): string {
  if (err instanceof AuthError) return CODE_TEXT[401] ?? fallback;
  if (err instanceof ApiError) {
    const mapped = CODE_TEXT[err.code];
    if (mapped) return mapped;
    const msg = err.message.trim();
    if (msg !== '' && !WRAPPED.test(msg)) return msg;
    warn('[api] 后端返回了包装过的错误，已换成通用文案', err);
    return fallback;
  }
  // TypeError: Failed to fetch 这类网络错误
  if (err instanceof TypeError) {
    warn('[api] 网络错误', err);
    return '网络连接失败，请检查网络后重试';
  }
  warn('[api] 未映射的错误', err);
  return fallback;
}
