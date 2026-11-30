/**
 * 后台 AI 助手页。
 *
 * 独立入口、独立上下文：只有管理员能进，可调用模型，不限次数，
 * 但每次调用按 `caller=admin` 单独打标核算成本。
 *
 * 回答只基于设置项值与帮助文档；不生成 C 端卡片、不碰播放数据。
 * UI 复用后台现有组件（Button/Toast），不新造一套。
 */
import { useState, type FormEvent } from 'react';
import { PaperPlaneRight, Sparkle } from '@phosphor-icons/react';
import { useToast } from '@/components/ui/Toast';
import { errorText } from '@/lib/errors';
import { askAdminAssistant, type AdminAssistantResult } from './admin-assistant-api';

export function AssistantPage() {
  const toast = useToast();
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [history, setHistory] = useState<Array<{ question: string; result: AdminAssistantResult }>>(
    [],
  );

  async function submit(event: FormEvent) {
    event.preventDefault();
    const message = input.trim();
    if (!message || busy) return;
    setBusy(true);
    try {
      const result = await askAdminAssistant(message);
      setHistory((prev) => [...prev, { question: message, result }]);
      setInput('');
    } catch (err) {
      toast.error(errorText(err, '助手调用失败'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
      <section className="pane min-h-0">
        <div className="pane-head">
          <Sparkle className="size-4 text-lime" aria-hidden />
          <h2 className="text-sm font-semibold text-fg">AI 助手</h2>
          <span className="text-xs text-fg3">基于设置项与帮助文档；不限次数，单独计成本</span>
          <span className="flex-1" />
        </div>

        <div className="pane-body">
          <div className="flex flex-col gap-4 p-4">
            {history.length === 0 ? (
              <p className="py-8 text-center text-sm text-fg3">
                问点什么吧，例如「助手额度在哪改」「采集并发怎么调」。
              </p>
            ) : (
              history.map((item, index) => (
                <div key={index} className="flex flex-col gap-2">
                  <p className="self-end rounded-panel bg-tile2 px-4 py-2 text-sm text-fg">
                    {item.question}
                  </p>
                  <div className="rounded-panel bg-surface px-4 py-3">
                    <p className="whitespace-pre-wrap text-sm leading-6 text-fg2">
                      {item.result.answer}
                    </p>
                    {item.result.usage.input_tokens + item.result.usage.output_tokens > 0 ? (
                      <p className="mt-2 text-xs text-fg3">
                        tokens：入 {item.result.usage.input_tokens} / 出{' '}
                        {item.result.usage.output_tokens}
                      </p>
                    ) : null}
                  </div>
                </div>
              ))
            )}
          </div>
        </div>
      </section>

      <form onSubmit={submit} className="flex shrink-0 gap-2 px-1 pb-1">
        <input
          value={input}
          onChange={(event) => setInput(event.target.value)}
          placeholder="问助手…"
          aria-label="后台助手输入"
          className="ctl min-w-0 flex-1"
          disabled={busy}
        />
        <button
          type="submit"
          className="btn btn-primary"
          disabled={busy || !input.trim()}
          aria-label="发送"
        >
          <PaperPlaneRight className="size-4" aria-hidden />
        </button>
      </form>
    </div>
  );
}
