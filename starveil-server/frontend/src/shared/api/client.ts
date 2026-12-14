import type { Envelope } from './types';

/**
 * C 端 API 客户端。
 *
 * - 同源 `/api/`，开发环境由 Vite 代理到 Go；
 * - 表单 `application/x-www-form-urlencoded`，与 Android 客户端一致；
 * - `apikey` / `keytime` 是历史契约参数，后端不校验，不能当安全机制；
 * - 只在这里 fetch，页面与 feature 禁止直连。
 */

/**
 * 接口前缀。导出是给"要直接交给 <video>/<img> 的地址"用的：
 * 那些地方不能走 fetch 包装，但必须和 REST 请求落在同一个前缀上。
 */
export const API_BASE = '/api/';

export class ApiError extends Error {
  constructor(
    readonly code: number,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export class NetworkError extends Error {
  constructor(message = '网络异常，请稍后重试') {
    super(message);
    this.name = 'NetworkError';
  }
}

export class AuthError extends ApiError {
  constructor(message: string) {
    super(401, message);
    this.name = 'AuthError';
  }
}

type Primitive = string | number | boolean | undefined | null;
export type QueryParams = Record<string, Primitive>;

const GET_KEYTIME_BUCKET_SEC = 60;

function signatureQuery(bucketSeconds = 1): URLSearchParams {
  const params = new URLSearchParams();
  // 后端不校验；保留契约只为兼容既有网关与日志口径。
  // GET 请求按分钟分桶，兼顾整数时间戳契约与浏览器/CDN 短期缓存命中。
  const nowSec = Math.floor(Date.now() / 1000);
  const keytime = bucketSeconds > 1 ? Math.floor(nowSec / bucketSeconds) * bucketSeconds : nowSec;
  params.set('apikey', 'web');
  params.set('keytime', String(keytime));
  return params;
}

export function buildQuery(params: QueryParams = {}, bucketSeconds = GET_KEYTIME_BUCKET_SEC): string {
  const query = signatureQuery(bucketSeconds);
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue;
    query.set(key, String(value));
  }
  return query.toString();
}

function formBody(body: Record<string, Primitive>): URLSearchParams {
  const form = new URLSearchParams();
  for (const [key, value] of Object.entries(body)) {
    if (value === undefined || value === null) continue;
    form.set(key, String(value));
  }
  return form;
}

type RequestOptions = {
  method?: 'GET' | 'POST' | 'DELETE';
  params?: QueryParams;
  body?: Record<string, Primitive>;
  formData?: FormData;
  signal?: AbortSignal;
  keepalive?: boolean;
};

async function requestEnvelope<T>(path: string, options: RequestOptions = {}): Promise<Envelope<T>> {
  const method = options.method ?? 'GET';
  const query = buildQuery(options.params, method === 'GET' ? GET_KEYTIME_BUCKET_SEC : 1);
  const url = `${API_BASE}${path}${query ? `?${query}` : ''}`;
  const headers: HeadersInit = { Accept: 'application/json' };
  const init: RequestInit = {
    method,
    headers,
    credentials: 'same-origin',
    signal: options.signal,
    ...(options.keepalive ? { keepalive: true } : {}),
  };

  if (method === 'POST') {
    if (options.formData) {
      // 不能手动设 Content-Type：浏览器要自己写 multipart boundary。
      init.body = options.formData;
    } else {
      headers['Content-Type'] = 'application/x-www-form-urlencoded';
      init.body = formBody(options.body ?? {});
    }
  }

  let response: Response;
  try {
    response = await fetch(url, init);
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error;
    throw new NetworkError();
  }

  let envelope: Envelope<T> | null = null;
  try {
    envelope = (await response.json()) as Envelope<T>;
  } catch {
    envelope = null;
  }

  if (response.status === 401) {
    throw new AuthError(envelope?.msg || '请先登录');
  }
  if (!envelope) throw new ApiError(response.status, `响应格式错误（HTTP ${response.status}）`);
  if (envelope.code !== 200) throw new ApiError(envelope.code, envelope.msg || '请求失败');
  return envelope;
}

export const api = {
  get: async <T>(path: string, params?: QueryParams, signal?: AbortSignal): Promise<T> =>
    (await requestEnvelope<T>(path, { params, signal })).data,
  post: async <T>(
    path: string,
    body?: Record<string, Primitive>,
    signalOrOptions?: AbortSignal | { signal?: AbortSignal; keepalive?: boolean },
  ): Promise<T> => {
    const opts =
      signalOrOptions && 'aborted' in signalOrOptions
        ? { signal: signalOrOptions }
        : (signalOrOptions ?? {});
    return (await requestEnvelope<T>(path, { method: 'POST', body, ...opts })).data;
  },
  del: async <T>(path: string, params?: QueryParams, signal?: AbortSignal): Promise<T> =>
    (await requestEnvelope<T>(path, { method: 'DELETE', params, signal })).data,
  getEnvelope: <T>(path: string, params?: QueryParams, signal?: AbortSignal) =>
    requestEnvelope<T>(path, { params, signal }),
  upload: async <T>(path: string, file: File): Promise<T> => {
    const form = new FormData();
    form.set('file', file);
    return (await requestEnvelope<T>(path, { method: 'POST', formData: form })).data;
  },
};
