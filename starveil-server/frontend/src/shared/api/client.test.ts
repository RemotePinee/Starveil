import { afterEach, describe, expect, it, vi } from 'vitest';
import { AuthError, NetworkError, api, buildQuery } from './client';

function respond(status: number, body: unknown): void {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })),
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('buildQuery', () => {
  it('always signs with apikey/keytime and skips empty values', () => {
    const params = new URLSearchParams(buildQuery({ wd: '星际', page: 2, empty: '', none: null }));
    expect(params.get('apikey')).toBe('web');
    expect(params.get('keytime')).toMatch(/^\d+$/);
    expect(params.get('wd')).toBe('星际');
    expect(params.get('page')).toBe('2');
    expect(params.has('empty')).toBe(false);
  });
});

describe('api', () => {
  it('unwraps a successful envelope', async () => {
    respond(200, { code: 200, msg: 'ok', data: { list: [] } });
    await expect(api.get<{ list: unknown[] }>('v1.main/banner')).resolves.toEqual({ list: [] });
  });

  it('surfaces business errors with code and message', async () => {
    respond(200, { code: 9001, msg: '参数错误', data: null });
    await expect(api.get('v1.vod')).rejects.toMatchObject({ name: 'ApiError', code: 9001, message: '参数错误' });
  });

  it('maps 401 to AuthError', async () => {
    respond(401, { code: 401, msg: '未登录', data: null });
    await expect(api.get('v1.user/detail')).rejects.toBeInstanceOf(AuthError);
  });

  it('normalizes transport failures', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new Error('offline'))));
    await expect(api.get('v1.main/site')).rejects.toBeInstanceOf(NetworkError);
  });

  it('posts form-encoded bodies', async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      new Response(JSON.stringify({ code: 200, msg: 'ok', data: null }), { status: 200 }),
    );
    vi.stubGlobal('fetch', fetchMock);
    await api.post('v1.auth/login', { user_name: 'demo', user_pwd: 'secret' });
    const init = fetchMock.mock.calls[0]?.[1];
    expect(init?.method).toBe('POST');
    const body = init?.body;
    expect(body).toBeInstanceOf(URLSearchParams);
    expect(body instanceof URLSearchParams ? body.get('user_name') : null).toBe('demo');
  });

  it('forwards keepalive option on POST requests', async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      new Response(JSON.stringify({ code: 200, msg: 'ok', data: 'ok' }), { status: 200 }),
    );
    vi.stubGlobal('fetch', fetchMock);
    await api.post('v1.vod/videoProgress', { vod_id: 1 }, { keepalive: true });
    expect(fetchMock.mock.calls[0]?.[1]?.keepalive).toBe(true);
  });

  it('buckets GET keytime to 60s multiples for short-lived HTTP caching', () => {
    const params = new URLSearchParams(buildQuery({ page: 1 }));
    expect(Number(params.get('keytime')) % 60).toBe(0);
  });

  it('sends DELETE requests with query parameters', async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      new Response(JSON.stringify({ code: 200, msg: 'ok', data: null }), { status: 200 }),
    );
    vi.stubGlobal('fetch', fetchMock);
    await api.del('v1.user/ulog', { ids: '1,2', type: 2 });
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(init?.method).toBe('DELETE');
    expect(String(url)).toContain('ids=1%2C2');
    expect(String(url)).toContain('type=2');
  });

  it('uploads multipart without setting a manual content type', async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      new Response(JSON.stringify({ code: 200, msg: 'ok', data: { file: '/upload/withdraw/1.png' } }), { status: 200 }),
    );
    vi.stubGlobal('fetch', fetchMock);
    const file = new File(['png'], 'qr.png', { type: 'image/png' });
    await api.upload<{ file: string }>('v1.upload/withdraw', file);
    const init = fetchMock.mock.calls[0]?.[1];
    expect(init?.body).toBeInstanceOf(FormData);
    const headers = init?.headers as Record<string, string> | undefined;
    expect(headers?.['Content-Type']).toBeUndefined();
  });
});
