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

/*
 * 在飞请求计数。
 *
 * 后台有一半页面是 `useEffect + api.get` 手工取数（没走 react-query），
 * 所以顶部进度条不能只读 useIsFetching——那样只有 4 个页面有反应。
 * 这里在 api 这一层统一计数：任何调用都算，一处覆盖全部页面。
 */
let inFlight = 0;
const inFlightListeners = new Set<() => void>();

function notifyInFlight(): void {
  for (const fn of inFlightListeners) fn();
}

/** 订阅在飞请求数：顶部进度条用 useSyncExternalStore 读它。 */
export function subscribeInFlight(fn: () => void): () => void {
  inFlightListeners.add(fn);
  return () => {
    inFlightListeners.delete(fn);
  };
}

export function getInFlight(): number {
  return inFlight;
}

/** 包一层计数：开始 +1，结束 -1；成功、失败都要减，否则条永远不消失。 */
function tracked<T>(p: Promise<T>): Promise<T> {
  inFlight += 1;
  notifyInFlight();
  return p.finally(() => {
    inFlight -= 1;
    notifyInFlight();
  });
}

/** 下载类直链（CSV 导出）用同一个前缀，避免各页自己拼字符串。 */
export function apiUrl(path: string): string {
  return BASE + path;
}

export type RequestOptions = {
  /**
   * 401 时是否先探一次 /session。
   *
   * 登录接口必须关掉：后端拒绝登录时返回 code=401 + "账号或口令错误"，
   * 套上会话探测会被改写成一个没有信息的 AuthError，运营只看到"未登录"。
   */
  probeSession?: boolean;
};

function readCookie(name: string): string {
  const hit = document.cookie
    .split('; ')
    .find((row) => row.startsWith(`${name}=`));
  return hit ? decodeURIComponent(hit.slice(name.length + 1)) : '';
}

async function request<T>(
  path: string,
  init: RequestInit = {},
  options: RequestOptions = {},
): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set('Accept', 'application/json');
  /*
   * FormData 不能设 Content-Type：浏览器要自己写 multipart 的 boundary，
   * 手动设成 application/json 会让后端收不到文件字段。
   */
  if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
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
    if (options.probeSession === false) {
      // 公开接口（登录）：401 就是业务拒绝，保留后端文案交给页面展示
      throw new ApiError(env?.code ?? 401, env?.msg || '登录失败');
    }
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

/**
 * 流式 POST（SSE）。后端按 `event: <name>\ndata: <json>\n\n` 写，这里逐事件回调。
 *
 * 不走 request()：它要 `resp.json()` 整个包成信封，流式响应永远到不了那一步。
 * CSRF / credentials / 401 探测仍与 request 保持一致，避免两套鉴权口径。
 */
export function stream(
  path: string,
  body: unknown,
  handlers: { onEvent: (event: string, data: unknown) => void; signal?: AbortSignal; silent?: boolean },
): Promise<void> {
  const work = (async () => {
    const headers = new Headers({ Accept: 'text/event-stream', 'Content-Type': 'application/json' });
    const csrf = readCookie('sf_csrf');
    if (csrf) headers.set('X-CSRF-Token', csrf);
    const resp = await fetch(BASE + path, {
      method: 'POST',
      body: JSON.stringify(body),
      headers,
      credentials: 'include',
      signal: handlers.signal,
    });
    if (resp.status === 401) {
      if (!(await sessionAlive())) throw new AuthError();
      throw new ApiError(401, '登录状态刚才出现波动，请重试');
    }
    if (!resp.ok || !resp.body) throw new ApiError(resp.status, `流式响应失败（HTTP ${resp.status}）`);
    const reader = resp.body.pipeThrough(new TextDecoderStream()).getReader();
    let buf = '';
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += value;
      let cut = buf.indexOf('\n\n');
      while (cut >= 0) {
        const chunk = buf.slice(0, cut);
        buf = buf.slice(cut + 2);
        let event = 'message';
        const data: string[] = [];
        for (const line of chunk.split('\n')) {
          if (line.startsWith('event:')) event = line.slice(6).trim();
          else if (line.startsWith('data:')) data.push(line.slice(5).trim());
        }
        if (data.length > 0) {
          try {
            handlers.onEvent(event, JSON.parse(data.join('\n')));
          } catch {
            // 单帧 JSON 坏了不该中断整段回答；跳过继续读下一帧。
          }
        }
        cut = buf.indexOf('\n\n');
      }
    }
  })();
  return handlers.silent ? work : tracked(work);
}

export const api = {
  /*
   * silent: 不计入在飞请求数，顶部进度条不动。
   *
   * 用于后台轮询与自动刷新——那不是"用户点了什么"，让条一次次闪
   * 只会让人以为页面在重载。用户操作（导航、点击、提交）保持默认。
   */
  get: <T>(path: string, init?: RequestInit, opts?: { silent?: boolean }) =>
    opts?.silent
      ? request<T>(path, init ?? {})
      : tracked(request<T>(path, init ?? {})),
  post: <T>(path: string, body: unknown, opts?: { silent?: boolean }) =>
    opts?.silent
      ? request<T>(path, { method: 'POST', body: JSON.stringify(body) })
      : tracked(request<T>(path, { method: 'POST', body: JSON.stringify(body) })),
  put: <T>(path: string, body: unknown) =>
    tracked(request<T>(path, { method: 'PUT', body: JSON.stringify(body) })),
  del: <T>(path: string, body?: unknown) =>
    tracked(request<T>(path, {
      method: 'DELETE',
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    })),
  /*
   * 文件上传。单独开一个方法而不是让调用方自己 fetch：
   * 走这里才会计入在飞请求数（顶部进度条要它驱动），CSRF 也由 request 统一补。
   * 不能用 api.post —— 它会把 body JSON.stringify，FormData 就废了。
   */
  upload: <T>(path: string, form: FormData) =>
    tracked(request<T>(path, { method: 'POST', body: form })),
};
/** 登录：账号 + 口令；启用 TOTP 的账号再带 6 位动态码。成功后下发 HttpOnly 会话 cookie 与可读 CSRF cookie。 */
export async function login(username: string, password: string, totpCode = ''): Promise<void> {
  // probeSession=false：登录失败的 401 是业务拒绝，不是掉线
  const body: Record<string, string> = { username, password };
  if (totpCode.trim()) body.totp_code = totpCode.trim();
  await request<{ token: string }>(
    'login',
    { method: 'POST', body: JSON.stringify(body) },
    { probeSession: false },
  );
}

export async function logout(): Promise<void> {
  await api.post('logout', {});
}

/* ---------- 当前登录人 ----------
 *
 * 后台所有需要落审计的接口都要带 operator，它必须等于登录用户名。
 * 后端 sessionInfo 当前只回 ok:true，等后端在 sessionInfo 里补 username 字段后
 * fetchOperator 就能拿到真名；在那之前用 sessionStorage 兜底——登录时写一次，
 * 刷新页面后还在。sessionStorage 不敏感（用户名本来就是登录表单输入的）。
 */

const OPERATOR_KEY = 'sf_operator';

/** 登录成功后立刻调用：把用户名写进 sessionStorage，供 operator 兜底。 */
export function rememberOperator(username: string) {
  try {
    sessionStorage.setItem(OPERATOR_KEY, username);
  } catch {
    /* 隐私模式下 sessionStorage 可能抛错，忽略——fetchOperator 会再试一次 sessionInfo */
  }
}

export type SessionInfo = { ok: boolean; username?: string };

/** 取当前登录用户名。优先从 sessionInfo 读，取不到回退 sessionStorage。 */
export async function fetchOperator(): Promise<string> {
  try {
    const info = await api.get<SessionInfo>('session', undefined, { silent: true });
    if (info.username) {
      rememberOperator(info.username);
      return info.username;
    }
  } catch {
    /* sessionInfo 失败：可能是 401（auth-guard 会处理），先用兜底 */
  }
  try {
    return sessionStorage.getItem(OPERATOR_KEY) ?? '';
  } catch {
    return '';
  }
}
