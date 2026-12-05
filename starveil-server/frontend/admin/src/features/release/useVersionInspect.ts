import { useCallback, useEffect, useRef, useState } from 'react';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';

export type VersionInspectResult = {
  id: string;
  url: string;
  status: 'running' | 'done' | 'error';
  downloaded: number;
  total: number;
  code: number;
  name: string;
  package: string;
  sha256: string;
  has_content_length: boolean;
  error?: string;
};

const POLL_INTERVAL_MS = 450;

export function formatInspectBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${bytes} B`;
}

/**
 * 封装「填入下载地址后自动拉取 APK、算 SHA-256 并回填 code/name」的后台任务轮询状态。
 *
 * 通过 latestUrlRef 丢弃已被新输入替代的旧任务回包，并把「点编辑加载已有行」与
 * 「人工修改/粘贴新链接」区分开，避免点一下编辑就反复重新拉包。
 */
export function useVersionInspect({
  onResolved,
  onAuthError,
}: {
  onResolved: (result: VersionInspectResult) => void;
  onAuthError: () => void;
}) {
  const [inspecting, setInspecting] = useState(false);
  const [status, setStatus] = useState<VersionInspectResult | null>(null);
  const [inspectError, setInspectError] = useState('');

  const latestUrlRef = useRef('');
  const baselineUrlRef = useRef('');
  const onResolvedRef = useRef(onResolved);
  const onAuthErrorRef = useRef(onAuthError);
  onResolvedRef.current = onResolved;
  onAuthErrorRef.current = onAuthError;

  const stopTimerRef = useRef<number | null>(null);
  const debounceTimerRef = useRef<number | null>(null);

  const clearTimers = useCallback(() => {
    if (stopTimerRef.current !== null) {
      window.clearTimeout(stopTimerRef.current);
      stopTimerRef.current = null;
    }
    if (debounceTimerRef.current !== null) {
      window.clearTimeout(debounceTimerRef.current);
      debounceTimerRef.current = null;
    }
  }, []);

  useEffect(() => clearTimers, [clearTimers]);

  const reset = useCallback(
    (baselineUrl = '') => {
      clearTimers();
      const normalized = baselineUrl.trim();
      latestUrlRef.current = normalized;
      baselineUrlRef.current = normalized;
      setInspecting(false);
      setStatus(null);
      setInspectError('');
    },
    [clearTimers],
  );

  const pollTask = useCallback(
    (taskId: string, targetUrl: string) => {
      const tick = async () => {
        if (latestUrlRef.current !== targetUrl) return;
        try {
          const snap = await api.get<VersionInspectResult>(
            `versions/inspect?id=${encodeURIComponent(taskId)}`,
            undefined,
            { silent: true },
          );
          if (latestUrlRef.current !== targetUrl) return;
          setStatus(snap);
          if (snap.status === 'running') {
            stopTimerRef.current = window.setTimeout(() => void tick(), POLL_INTERVAL_MS);
            return;
          }
          setInspecting(false);
          if (snap.status === 'done') {
            baselineUrlRef.current = targetUrl;
            setInspectError('');
            onResolvedRef.current(snap);
            return;
          }
          setInspectError(snap.error || '安装包解析失败');
        } catch (err) {
          if (latestUrlRef.current !== targetUrl) return;
          setInspecting(false);
          if (err instanceof AuthError) onAuthErrorRef.current();
          else setInspectError(errorText(err, '安装包校验状态查询失败'));
        }
      };
      stopTimerRef.current = window.setTimeout(() => void tick(), POLL_INTERVAL_MS);
    },
    [],
  );

  const runInspect = useCallback(
    async (rawUrl: string) => {
      const targetUrl = rawUrl.trim();
      if (!/^https:\/\/[^/\s]+/i.test(targetUrl)) {
        setInspectError('请输入以 https:// 开头的完整安装包直链');
        return;
      }
      clearTimers();
      latestUrlRef.current = targetUrl;
      baselineUrlRef.current = targetUrl;
      setInspecting(true);
      setInspectError('');
      setStatus(null);

      try {
        const snap = await api.post<VersionInspectResult>(
          'versions/inspect',
          { url: targetUrl },
          { silent: true },
        );
        if (latestUrlRef.current !== targetUrl) return;
        setStatus(snap);
        if (snap.status === 'done') {
          setInspecting(false);
          onResolvedRef.current(snap);
          return;
        }
        if (snap.status === 'error') {
          setInspecting(false);
          setInspectError(snap.error || '安装包解析失败');
          return;
        }
        pollTask(snap.id, targetUrl);
      } catch (err) {
        if (latestUrlRef.current !== targetUrl) return;
        setInspecting(false);
        if (err instanceof AuthError) onAuthErrorRef.current();
        else setInspectError(errorText(err, '启动安装包校验失败'));
      }
    },
    [clearTimers, pollTask],
  );

  const notifyUrlChange = useCallback(
    (rawUrl: string) => {
      const targetUrl = rawUrl.trim();
      latestUrlRef.current = targetUrl;
      clearTimers();
      if (targetUrl !== baselineUrlRef.current) {
        setInspecting(false);
        setStatus(null);
        setInspectError('');
      }
      if (!targetUrl || targetUrl === baselineUrlRef.current) return;
      if (!/^https:\/\/[^/\s]+\.[^/\s]+\/.+/i.test(targetUrl)) return;
      debounceTimerRef.current = window.setTimeout(() => {
        void runInspect(targetUrl);
      }, 750);
    },
    [clearTimers, runInspect],
  );

  const triggerOnBlur = useCallback(
    (rawUrl: string) => {
      const targetUrl = rawUrl.trim();
      if (!targetUrl || targetUrl === baselineUrlRef.current) return;
      if (!/^https:\/\/[^/\s]+\.[^/\s]+\/.+/i.test(targetUrl)) return;
      void runInspect(targetUrl);
    },
    [runInspect],
  );

  return {
    inspecting,
    status,
    inspectError,
    reset,
    runInspect,
    notifyUrlChange,
    triggerOnBlur,
  };
}
