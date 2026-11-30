import { API_BASE } from './client';

/**
 * AI 助手 C 端契约（后端 `v1.assistant/chat`，SSE）。
 *
 * 请求：POST JSON `{message}`，服务端 HttpOnly cookie `sf_assistant` 带会话，客户端不传历史。
 * 响应：`text/event-stream`，每条 `data: <json>\n\n`，事件按序：
 *   meta → delta* → cards? → done
 * 降级时 HTTP 仍 200，`meta.degraded=true` + `degraded_reason`。
 *
 * 不走 api 封装：api 统一解析 `{code,msg,data}` 信封，SSE 是流式裸 body，
 * 必须自己读 ReadableStream。
 */

export type AssistantTier = 'guest' | 'user' | 'member';

export type AssistantDegradedReason =
  | 'quota_exceeded'
  | 'redis_unavailable'
  | 'model_unavailable'
  | 'guest_keyword'
  /** 同一 IP 并发流超限（后端 ≤2），本次降级为关键词搜索 */
  | 'too_many_streams';

/** 助手返回的一张片卡：只含 DB 真实字段。 */
export type AssistantCard = {
  vod_id: number;
  vod_name: string;
  vod_pic: string;
  vod_pic_slide?: string | null;
  vod_year?: string | null;
  vod_area?: string | null;
  type_name?: string | null;
  /** 已截断 ≤80 字 */
  vod_blurb?: string | null;
  vod_score?: string | null;
  url_count?: number;
  /** 无可播线路时为 null，卡片播放按钮隐藏 */
  play_target?: { sid: number; episode: number } | null;
  /** 仅 rerank 开启时下发 */
  reason?: string | null;
};

export type AssistantMeta = {
  type: 'meta';
  session_id: string;
  tier: AssistantTier;
  degraded: boolean;
  degraded_reason: AssistantDegradedReason | '';
};

export type AssistantDelta = { type: 'delta'; text: string };
export type AssistantCards = { type: 'cards'; cards: AssistantCard[] };
export type AssistantDone = { type: 'done' };
export type AssistantError = { type: 'error'; code: string; message: string };

export type AssistantEvent =
  | AssistantMeta
  | AssistantDelta
  | AssistantCards
  | AssistantDone
  | AssistantError;

/** 一次对话的累积结果，页面直接渲染。 */
export type AssistantResult = {
  text: string;
  cards: AssistantCard[];
  degraded: boolean;
  degradedReason: AssistantDegradedReason | '';
  tier: AssistantTier;
  sessionId: string;
};

/**
 * 发一条消息并消费 SSE 流。
 *
 * onEvent 用于增量渲染（delta 逐段追加）；Promise 在 done/error 或流结束时 resolve。
 * 传入 signal 可在组件卸载时取消请求（后端会跟着取消上游 LLM）。
 */
export async function askAssistant(
  message: string,
  options: {
    signal?: AbortSignal;
    onEvent?: (event: AssistantEvent) => void;
  } = {},
): Promise<AssistantResult> {
  const response = await fetch(`${API_BASE}v1.assistant/chat`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
    credentials: 'same-origin',
    body: JSON.stringify({ message }),
    signal: options.signal,
  });

  if (!response.ok || !response.body) {
    throw new Error(`助手接口失败（HTTP ${response.status}）`);
  }

  const result: AssistantResult = {
    text: '',
    cards: [],
    degraded: false,
    degradedReason: '',
    tier: 'guest',
    sessionId: '',
  };

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      // SSE 以空行分隔事件；最后一段可能不完整，留在 buffer 等下一块
      let boundary = buffer.indexOf('\n\n');
      while (boundary >= 0) {
        const chunk = buffer.slice(0, boundary);
        buffer = buffer.slice(boundary + 2);
        const event = parseEvent(chunk);
        if (event) {
          applyEvent(result, event);
          options.onEvent?.(event);
        }
        boundary = buffer.indexOf('\n\n');
      }
    }
  } finally {
    reader.releaseLock();
  }

  return result;
}

/** 解析一个 SSE 块：只取 `data:` 行，JSON 解不出来就当心跳丢弃。 */
function parseEvent(chunk: string): AssistantEvent | null {
  const data = chunk
    .split('\n')
    .filter((line) => line.startsWith('data:'))
    .map((line) => line.slice(5).trimStart())
    .join('');
  if (!data) return null;
  try {
    return JSON.parse(data) as AssistantEvent;
  } catch {
    return null;
  }
}

/** 把单个事件合并进累积结果。 */
function applyEvent(result: AssistantResult, event: AssistantEvent): void {
  switch (event.type) {
    case 'meta':
      result.sessionId = event.session_id;
      result.tier = event.tier;
      result.degraded = event.degraded;
      result.degradedReason = event.degraded_reason;
      break;
    case 'delta':
      result.text += event.text;
      break;
    case 'cards':
      result.cards = event.cards;
      break;
    case 'error':
      throw new Error(event.message || '助手返回错误');
    case 'done':
    default:
      break;
  }
}
