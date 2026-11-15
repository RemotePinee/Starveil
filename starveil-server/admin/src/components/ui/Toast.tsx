/**
 * Toast：底部居中的一次性提示，2.4 秒后自己淡出。
 *
 * 之前把「已保存」直接写在面板标题旁边，占着一行又忽隐忽现，
 * 视觉上像多出来的一块标签。这类反馈应该浮起来、然后消失。
 */
import { useEffect, useState } from 'react';

export function Toast({ text }: { text: string }) {
  const [shown, setShown] = useState(text);

  useEffect(() => {
    if (!text) return;
    setShown(text);
    const t = setTimeout(() => setShown(''), 2400);
    return () => clearTimeout(t);
  }, [text]);

  if (!shown) return null;

  return (
    <div
      role="status"
      className="pointer-events-none fixed bottom-10 left-1/2 z-50 -translate-x-1/2 rounded-pill bg-fg px-3.5 py-1.5 text-mini font-semibold text-canvas shadow-pop"
    >
      {shown}
    </div>
  );
}
