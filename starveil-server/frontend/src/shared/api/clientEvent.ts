import { api } from './client';

/**
 * 客户端埋点：`POST v1.client/event`。
 *
 * 契约（架构 v7）：
 * - 事件白名单：只允许 vod_card_click 这类明确列出的事件，未知事件直接丢弃；
 * - 字段：event / vod_id / target(detail|play) / position(assistant:<index>) / platform；
 * - 不存 IP、用户 ID 等 PII（服务端按 IP 限频但只做计数不落库）；
 * - fire-and-forget，不阻塞跳转：优先 sendBeacon，不支持时退回 keepalive fetch。
 */

/** 允许上报的事件名；新增事件必须同步后端白名单。 */
export type ClientEventName = 'vod_card_click';

/** 点击目标：主体进详情，播放按钮直接进播放页。 */
export type ClientEventTarget = 'detail' | 'play';

export type ClientEventInput = {
  event: ClientEventName;
  vod_id: number;
  target: ClientEventTarget;
  /** 形如 `assistant:3`（1-based）；其它页面用各自前缀。 */
  position: string;
};

/** 位置格式校验：`前缀:序号`，序号 1-4 位数字。 */
const POSITION_PATTERN = /^[a-z_]{1,32}:[0-9]{1,4}$/;

/**
 * 上报一次客户端事件。
 *
 * 参数不合法时静默丢弃：埋点错误不能影响用户操作，
 * 也不该把脏数据写进 `client_event` 表。
 *
 * 编码：后端契约（0095 / PR#17）是 form，`event/vod_id/target/position/platform`
 * 五个字段走 `r.ParseForm()`。sendBeacon 用 `text/plain` 免预检但 body 仍是 form 串；
 * fetch 兜底走 api.post，同样是 x-www-form-urlencoded。
 */
export function trackClientEvent(input: ClientEventInput): void {
  if (!input.event) return;
  if (!Number.isInteger(input.vod_id) || input.vod_id <= 0) return;
  if (input.target !== 'detail' && input.target !== 'play') return;
  if (!POSITION_PATTERN.test(input.position)) return;

  const fields = {
    event: input.event,
    vod_id: input.vod_id,
    target: input.target,
    position: input.position,
    platform: 'web',
  };

  const form = new URLSearchParams({
    event: fields.event,
    vod_id: String(fields.vod_id),
    target: fields.target,
    position: fields.position,
    platform: fields.platform,
  });
  const payload = form.toString();
  // 后端上限 2KB：超了直接丢弃，不发一个必然被拒的请求
  if (payload.length > 2048) return;

  if (typeof navigator !== 'undefined' && typeof navigator.sendBeacon === 'function') {
    try {
      // 契约固定 application/x-www-form-urlencoded（Go ParseForm 不保证 multipart）。
      // 非 simple content-type 会触发 CORS 预检；同源 /api 无跨域，预检不产生额外往返。
      const blob = new Blob([payload], { type: 'application/x-www-form-urlencoded' });
      if (navigator.sendBeacon(apiUrl('v1.client/event'), blob)) return;
    } catch {
      // 落到下面的 fetch 兜底
    }
  }
  void api.post<unknown>('v1.client/event', fields).catch(() => undefined);
}

/** sendBeacon 需要绝对路径：拼上 API 前缀。 */
function apiUrl(path: string): string {
  return `/api/${path}`;
}
