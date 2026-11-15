/**
 * 后台 API 客户端。
 *
 * 约定：
 * - 会话走 HttpOnly cookie，因此所有请求带 credentials: 'include'；
 * - 写操作需要 CSRF 双提交：从 sf_csrf cookie 读值放到 X-CSRF-Token；
 * - 响应壳统一 {code,msg,data}，code!==200 抛 ApiError，调用方只处理异常。
 */

export type Envelope<T> = { code: number; msg: string; data: T };

export class ApiError extends Error {
  constructor(
    readonly code: number,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export class AuthError extends Error {
  constructor() {
    super('未登录');
    this.name = 'AuthError';
  }
}

const BASE = '/admin/api/';

function readCookie(name: string): string {
  const hit = document.cookie
    .split('; ')
    .find((row) => row.startsWith(`${name}=`));
  return hit ? decodeURIComponent(hit.slice(name.length + 1)) : '';
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set('Accept', 'application/json');
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  const method = (init.method ?? 'GET').toUpperCase();
  if (method !== 'GET') {
    const csrf = readCookie('sf_csrf');
    if (csrf) headers.set('X-CSRF-Token', csrf);
  }

  const resp = await fetch(BASE + path, { ...init, headers, credentials: 'include' });
  let env: Envelope<T> | null = null;
  try {
    env = (await resp.json()) as Envelope<T>;
  } catch {
    env = null;
  }
  if (resp.status === 401) {
    /*
     * 401 先探一次会话，避免"网络抖一下就把人踢回登录页"。
     * 探测仍然 401 才是真的掉线；探测成功说明刚才是并发/瞬时问题，
     * 抛普通错误让页面保留当前内容，用户点重试即可。
     */
    const alive = await sessionAlive();
    if (alive) throw new ApiError(401, '登录状态刚才出现波动，请重试');
    throw new AuthError();
  }
  if (!env) throw new ApiError(resp.status, `响应不是 JSON（HTTP ${resp.status}）`);
  if (env.code !== 200) throw new ApiError(env.code, env.msg);
  return env.data;
}

/** sessionAlive 检查后台会话是否仍然有效（用于区分"真掉线"和瞬时 401）。 */
async function sessionAlive(): Promise<boolean> {
  try {
    const r = await fetch(`${BASE}session`, { credentials: 'include', headers: { Accept: 'application/json' } });
    return r.ok;
  } catch {
    return false;
  }
}

export const api = {
  get: <T>(path: string) => request<T>(path),
  post: <T>(path: string, body: unknown) =>
    request<T>(path, { method: 'POST', body: JSON.stringify(body) }),
  put: <T>(path: string, body: unknown) =>
    request<T>(path, { method: 'PUT', body: JSON.stringify(body) }),
  del: <T>(path: string) => request<T>(path, { method: 'DELETE' }),
};

/** 登录：账号 + 口令；成功后服务端下发 HttpOnly 会话 cookie 与可读的 CSRF cookie。 */
export async function login(username: string, password: string): Promise<void> {
  await api.post<{ token: string }>('login', { username, password });
}

export async function logout(): Promise<void> {
  await api.post('logout', {});
}
