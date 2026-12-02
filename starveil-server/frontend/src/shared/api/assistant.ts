import { API_BASE } from './client';

/**
 * AI 助手 C 端契约（后端 `v1.assistant/chat` SSE + `v1.assistant/wishlist` 求片）。
 */

export type AssistantTier = 'guest' | 'user' | 'member';

export type AssistantDegradedReason =
  | 'quota_exceeded'
  | 'redis_unavailable'
  | 'model_unavailable'
  | 'guest_keyword'
  | 'too_many_streams';

export type AssistantCardAvailability = 'playable' | 'app_only' | 'unlisted';

/** 助手返回的一张片卡：支持库内可播、App 专享短剧与未收录求片卡。 */
export type AssistantCard = {
  vod_id: number;
  vod_name: string;
  vod_pic: string;
  vod_pic_slide?: string | null;
  vod_year?: string | null;
  vod_area?: string | null;
  type_name?: string | null;
  vod_blurb?: string | null;
  vod_score?: string | null;
  vod_remarks?: string | null;
  url_count?: number;
  is_shortplay?: boolean;
  availability?: AssistantCardAvailability;
  play_target?: { sid: number; episode: number } | null;
  reason?: string | null;
};

export type AssistantMeta = {
  type: 'meta';
  tier: AssistantTier;
  degraded: boolean;
  degraded_reason: AssistantDegradedReason | '';
};

export type AssistantStatus = { type: 'status'; step?: string; text: string };
export type AssistantDelta = { type: 'delta'; text: string };
export type AssistantCards = { type: 'cards'; cards: AssistantCard[] };
export type AssistantDone = { type: 'done' };
export type AssistantError = { type: 'error'; code: string; message: string };

export type AssistantEvent =
  | AssistantMeta
  | AssistantStatus
  | AssistantDelta
  | AssistantCards
  | AssistantDone
  | AssistantError;

export type AssistantResult = {
  text: string;
  cards: AssistantCard[];
  degraded: boolean;
  degradedReason: AssistantDegradedReason | '';
  tier: AssistantTier;
};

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
    body: JSON.stringify({ message, platform: 'web' }),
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
  };

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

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

/** 登记未收录影片的求片需求。 */
export async function requestAssistantWishlist(payload: {
  vod_name: string;
  vod_year?: string | null;
  type_name?: string | null;
}): Promise<{ recorded: boolean; hits: number }> {
  const response = await fetch(`${API_BASE}v1.assistant/wishlist`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'same-origin',
    body: JSON.stringify({
      vod_name: payload.vod_name,
      vod_year: payload.vod_year ?? '',
      type_name: payload.type_name ?? '',
    }),
  });
  if (!response.ok) {
    throw new Error(`求片提交失败（HTTP ${response.status}）`);
  }
  const json = (await response.json()) as {
    code: number;
    msg?: string;
    data?: { recorded: boolean; hits: number };
  };
  if (json.code !== 200 || !json.data) {
    throw new Error(json.msg || '求片提交失败');
  }
  return json.data;
}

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

function applyEvent(result: AssistantResult, event: AssistantEvent): void {
  switch (event.type) {
    case 'meta':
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
    case 'status':
    case 'done':
    default:
      break;
  }
}
