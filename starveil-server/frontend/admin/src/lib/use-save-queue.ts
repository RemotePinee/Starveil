/**
 * 串行保存队列：单飞 + 合并 + 失败回滚。
 *
 * 为什么需要它：像首页编排这种"点一下开关就发一次整份配置"的页面，
 * 原来的写法是「先改 state → await PUT」，连点两下就是两个并发 PUT，
 * 谁后到就覆盖谁；失败了界面还停在"已改"的样子，刷新才发现没存上。
 *
 * 这里保证：
 * - 同一时刻只有一个请求在飞（单飞），保存中 UI 可以据此禁用控件；
 * - 飞行期间再来的修改只保留最后一份（合并），不会排队打一串请求；
 * - 只有成功才更新 lastSaved 快照，失败回滚到快照。
 */
import { useCallback, useEffect, useRef, useState } from 'react';

export type SaveQueue<T> = {
  /** 提交一份新状态；保存中提交会合并成"最后一次"。 */
  submit: (next: T) => void;
  /** 数据刚加载完时标一次快照，失败回滚才有落脚点。 */
  markSaved: (value: T) => void;
  /** 是否有请求在飞（用于禁用控件）。 */
  saving: boolean;
};

export function useSaveQueue<T>({
  persist,
  rollback,
  onError,
  onSaved,
}: {
  persist: (value: T) => Promise<void>;
  rollback: (value: T) => void;
  onError: (err: unknown) => void;
  onSaved?: () => void;
}): SaveQueue<T> {
  const [saving, setSaving] = useState(false);
  // 回调存 ref：调用方每次渲染都会新建闭包，直接进依赖会让队列重建
  const io = useRef({ persist, rollback, onError, onSaved });
  useEffect(() => {
    io.current = { persist, rollback, onError, onSaved };
  }, [persist, rollback, onError, onSaved]);

  const lastSaved = useRef<T | null>(null);
  const queued = useRef<{ value: T } | null>(null);
  const running = useRef(false);

  const markSaved = useCallback((value: T) => {
    lastSaved.current = value;
  }, []);

  const drain = useCallback(async (first: T) => {
    running.current = true;
    setSaving(true);
    let pending: T | null = first;
    try {
      while (pending !== null) {
        await io.current.persist(pending);
        lastSaved.current = pending;
        pending = queued.current?.value ?? null;
        queued.current = null;
      }
      io.current.onSaved?.();
    } catch (err) {
      queued.current = null;
      if (lastSaved.current !== null) io.current.rollback(lastSaved.current);
      io.current.onError(err);
    } finally {
      running.current = false;
      setSaving(false);
    }
  }, []);

  const submit = useCallback(
    (next: T) => {
      if (running.current) {
        queued.current = { value: next };
        return;
      }
      void drain(next);
    },
    [drain],
  );

  return { submit, markSaved, saving };
}
