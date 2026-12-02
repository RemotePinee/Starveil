/**
 * 后台助手契约（`POST /admin/api/assistant/chat`，SSE）。
 *
 * 支持双模式：
 * - `agent`：多轮工具推理（查阅手册、站点设置、片库健康、采集队列、AI 用量与求片热榜）
 * - `kb`：纯本地知识库直查（零模型成本，快速稳定）
 */
import { ApiError, api, stream } from '@/lib/api';

export type AdminAssistantMode = 'agent' | 'kb' | 'auto';

export type AdminWishlistItem = {
  id: number;
  vod_name: string;
  vod_year: string;
  type_name: string;
  hits: number;
  status: 'pending' | 'fulfilled' | 'ignored';
  last_requested_at: string;
};

export async function fetchAdminWishlist(status = 'all'): Promise<AdminWishlistItem[]> {
  const data = await api.get<{ list?: AdminWishlistItem[] }>(
    `assistant/wishlist?status=${encodeURIComponent(status)}`,
    undefined,
    { silent: true },
  );
  return data.list ?? [];
}

export async function updateWishlistStatus(
  id: number,
  status: 'fulfilled' | 'ignored',
): Promise<void> {
  await api.post('assistant/wishlist/status', { id, status });
}

export async function deleteWishlistItem(id: number): Promise<void> {
  await api.post('assistant/wishlist/delete', { id });
}

export async function clearWishlist(scope: 'done' | 'all'): Promise<number> {
  const res = await api.post<{ deleted?: number }>('assistant/wishlist/clear', { scope });
  return res.deleted ?? 0;
}

export type AdminAssistantUsage = {
  input_tokens: number;
  output_tokens: number;
};

export type AdminAssistantSource = {
  title: string;
  section: string;
  snippet: string;
};

export type AdminAssistantTurn = {
  role: 'user' | 'assistant';
  content: string;
};

export type AdminAssistantResult = {
  mode?: 'agent' | 'kb';
  answer: string;
  sources?: AdminAssistantSource[] | null;
  usage: AdminAssistantUsage;
};

export async function askAdminAssistantStream(
  message: string,
  options: {
    mode?: AdminAssistantMode;
    history?: AdminAssistantTurn[];
    onDelta: (text: string) => void;
    onStatus?: (step: string) => void;
    signal?: AbortSignal;
  },
): Promise<AdminAssistantResult> {
  const box: { result: AdminAssistantResult | null; failure: string } = { result: null, failure: '' };
  await stream(
    'assistant/chat',
    {
      message,
      mode: options.mode ?? 'auto',
      history: options.history ?? [],
    },
    {
      signal: options.signal,
      silent: true,
      onEvent: (event, data) => {
        if (event === 'status') {
          if (data && typeof data === 'object' && 'text' in data && typeof data.text === 'string') {
            options.onStatus?.(data.text);
          }
        } else if (event === 'delta') {
          if (data && typeof data === 'object' && 'text' in data && typeof data.text === 'string') {
            if (data.text) options.onDelta(data.text);
          }
        } else if (event === 'done') {
          box.result = data as AdminAssistantResult;
        } else if (event === 'error') {
          box.failure =
            data && typeof data === 'object' && 'message' in data && typeof data.message === 'string'
              ? data.message
              : '回答失败';
        }
      },
    },
  );
  if (box.failure) throw new ApiError(400, box.failure);
  if (!box.result) throw new ApiError(0, '回答中断，请重试');
  return box.result;
}
