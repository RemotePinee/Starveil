/**
 * 后台根路由错误页：任何页面渲染/懒加载失败都落到这里，而不是白屏。
 * 不展示堆栈或原始异常文本（可能带接口地址/内部字段），只给可重试的出口。
 *
 * 发版后最常见的失败是「懒加载的 chunk 已经不在服务器上了」：
 * 页面还停在旧 index.html，点导航时才去取旧哈希的 js，必然 404。
 * 这种情况自动刷新一次就能拿到新 index，不必让人对着错误页发愣；
 * 用 sessionStorage 记一次，避免服务器真挂时陷入刷新死循环。
 */
import { useEffect } from 'react';

const RELOAD_KEY = 'starveil-admin-chunk-reload';
/** 判断是否属于「旧 chunk 取不到」这一类失败。 */
const CHUNK_FAILURE = /dynamically imported module|Importing a module script failed|ChunkLoadError|Loading chunk \d+ failed/i;

export function AdminError({ error, reset }: { error: unknown; reset: () => void }) {
  useEffect(() => {
    const text = error instanceof Error ? `${error.name}: ${error.message}` : String(error ?? '');
    if (!CHUNK_FAILURE.test(text)) return;
    if (sessionStorage.getItem(RELOAD_KEY) === '1') return;
    sessionStorage.setItem(RELOAD_KEY, '1');
    window.location.reload();
  }, [error]);

  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-tile px-6 text-center">
      <p className="text-lg font-semibold text-fg">页面加载失败</p>
      <p className="max-w-md text-sm text-fg2">
        可能是网络中断或刚发布了新版本。刷新后仍然失败，请联系技术查看服务端日志。
      </p>
      <button type="button" className="btn btn-primary" onClick={reset}>
        重试
      </button>
    </div>
  );
}
