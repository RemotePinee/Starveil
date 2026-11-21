/**
 * 后台根路由错误页：任何页面渲染/懒加载失败都落到这里，而不是白屏。
 * 不展示堆栈或原始异常文本（可能带接口地址/内部字段），只给可重试的出口。
 */
export function AdminError({ reset }: { error: unknown; reset: () => void }) {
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
