/**
 * 搜索输入的防抖值。
 *
 * 列表页每敲一个字就打一次接口：既浪费后端配额，也因为响应乱序
 * 出现"搜 A 的结果盖住搜 AB 的结果"。300ms 是手感与请求量的折中。
 */
import { useEffect, useState } from 'react';

export function useDebouncedValue<T>(value: T, delay = 300): T {
  const [debounced, setDebounced] = useState(value);

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delay);
    return () => window.clearTimeout(timer);
  }, [value, delay]);

  return debounced;
}
