/**
 * 脏数据离开拦截。
 *
 * 设置页与编排页都有"N 项待保存"，但全仓原来没有任何离开提示：
 * 点一下侧栏、按一下刷新，改了一半的东西就没了。
 * 这里同时兜住两个出口：
 * - 关标签/刷新：beforeunload（浏览器只允许弹它自己的确认框）
 * - 站内路由跳转：TanStack Router 的 blocker（用 window.confirm 收口，
 *   项目没有自建对话框体系，硬塞一套会与现有 Toast 风格打架）
 */
import { useEffect } from 'react';
import { useBlocker } from '@tanstack/react-router';

export function useUnsavedGuard(dirty: boolean, message = '有未保存的修改，确定离开？') {
  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      // 现代浏览器忽略自定义文案，但 returnValue 仍是"要拦截"的信号
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [dirty]);

  // withResolver: true → 由这里接管"跳还是留"，proceed() 放行、reset() 取消
  const blocker = useBlocker({
    shouldBlockFn: ({ current, next }) => dirty && current.pathname !== next.pathname,
    enableBeforeUnload: false,
    withResolver: true,
  });

  useEffect(() => {
    if (blocker.status !== 'blocked') return;
    if (window.confirm(message)) blocker.proceed();
    else blocker.reset();
  }, [blocker, message]);
}
