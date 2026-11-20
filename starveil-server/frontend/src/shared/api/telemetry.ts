import { onCLS, onINP, onLCP, onTTFB, type Metric } from 'web-vitals';

/**
 * 前端观测：错误 + Core Web Vitals。
 *
 * 不引 Sentry SDK：没有 DSN 的 SDK 只是一个更重的空壳，而这里需要的是
 * "有端点就上报、没端点就彻底安静"。端点由构建期 `VITE_TELEMETRY_URL`
 * 注入，约定是一个收 JSON 的 POST（自建或任意兼容的采集网关）。
 *
 * 放在 shared/api 而不是 shared/lib：仓库约定只有这里可以 fetch。
 */

type Payload = {
  kind: 'error' | 'vital';
  path: string;
  name?: string;
  value?: number;
  message?: string;
  source?: string;
  line?: number;
};

const endpoint = import.meta.env.VITE_TELEMETRY_URL as string | undefined;
const seen = new Set<string>();
const MAX_ERRORS = 20;

function send(payload: Payload): void {
  if (!endpoint) return;
  const body = JSON.stringify({ ...payload, ts: Date.now(), ua: navigator.userAgent });
  try {
    void fetch(endpoint, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body,
      keepalive: true,
    }).catch(() => undefined);
  } catch {
    // 观测失败不能影响页面：吞掉是刻意的。
  }
}

function reportError(message: string, source = '', line = 0): void {
  if (!message) return;
  const key = `${message}|${source}|${line}`;
  if (seen.has(key) || seen.size >= MAX_ERRORS) return;
  seen.add(key);
  send({ kind: 'error', path: location.pathname, message: message.slice(0, 500), source, line });
}

function reportVital(metric: Metric): void {
  send({ kind: 'vital', path: location.pathname, name: metric.name, value: Math.round(metric.value * 100) / 100 });
}

/** 只在入口调用一次；重复调用会被事件监听去重（同名 key 只发一条）。 */
export function installTelemetry(): void {
  if (typeof window === 'undefined') return;

  window.addEventListener('error', (event) => {
    reportError(event.message, event.filename, event.lineno);
  });
  window.addEventListener('unhandledrejection', (event) => {
    const reason = event.reason;
    reportError(reason instanceof Error ? reason.message : String(reason));
  });

  onLCP(reportVital);
  onCLS(reportVital);
  onINP(reportVital);
  onTTFB(reportVital);
}
