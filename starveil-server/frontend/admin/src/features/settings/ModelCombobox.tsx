/**
 * 模型名组合框：能直接输入，也能从端点拉取后点选。
 *
 * 为什么不拆成「输入框 + 拉取按钮 + 当前模型」三行：模型名本来就是模型接入
 * 这一项的值，拆开会让一个字段占三行，运营还得在"填"和"选"之间来回看。
 * 这里拉取结果直接挂在输入框下方，点选即写入，手输照样生效。
 *
 * 复用全局 Select 的视觉（tile2 面、rounded-control、shadow-pop），
 * 不引入第二套下拉样式。
 */
import { useEffect, useRef, useState } from 'react';
import { api } from '@/lib/api';

export function ModelCombobox({
  value,
  onChange,
  ariaLabel,
}: {
  value: string;
  onChange: (value: string) => void;
  ariaLabel: string;
}) {
  const [open, setOpen] = useState(false);
  const [models, setModels] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [loaded, setLoaded] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  async function load() {
    setBusy(true);
    setError('');
    try {
      const res = await api.get<{ models: string[] }>('assistant/llm-models');
      const list = res.models ?? [];
      setModels(list);
      setLoaded(true);
      if (list.length === 0) setError('端点没有返回模型，可手动输入');
    } catch (err) {
      // 后端已把「端点不可达 / HTTP 401 / 解析失败」翻译成人话，吞掉只剩一句
      // 「先保存」会让运营误以为是没保存，实际多是地址少了 /v1 或密钥不对。
      setError(err instanceof Error ? err.message : '拉取失败：先保存接口地址与密钥');
    } finally {
      setBusy(false);
    }
  }

  function openList() {
    setOpen(true);
    if (!loaded && !busy) void load();
  }

  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      if (!box.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, [open]);

  const keyword = value.trim().toLowerCase();
  const filtered = keyword
    ? models.filter((model) => model.toLowerCase().includes(keyword))
    : models;

  return (
    <div ref={box} className="relative min-w-0 flex-1">
      <div className="flex h-(--sf-control-height) items-center gap-1.5 rounded-control bg-tile2 px-2.5">
        <input
          value={value}
          onChange={(event) => onChange(event.target.value)}
          onFocus={openList}
          placeholder="输入或选择模型"
          aria-label={ariaLabel}
          className="min-w-0 flex-1 bg-transparent text-sm text-fg outline-none placeholder:text-fg3"
        />
        <button
          type="button"
          onClick={() => (open ? setOpen(false) : openList())}
          aria-label="拉取模型列表"
          className="shrink-0 text-kicker text-fg3 transition-colors hover:text-fg"
        >
          {busy ? '…' : '▾'}
        </button>
      </div>
      {open ? (
        <div className="absolute left-0 right-0 top-full z-[70] mt-1 max-h-56 overflow-auto rounded-control bg-tile2 p-1 shadow-pop">
          {busy ? <p className="px-2 py-1.5 text-mini text-fg3">拉取中…</p> : null}
          {error ? <p className="px-2 py-1.5 text-mini text-tomato">{error}</p> : null}
          {!busy && !error && filtered.length === 0 ? (
            <p className="px-2 py-1.5 text-mini text-fg3">可手动输入</p>
          ) : null}
          {filtered.map((model) => (
            <button
              key={model}
              type="button"
              onClick={() => {
                onChange(model);
                setOpen(false);
              }}
              className="flex w-full items-center rounded-tiny px-2 py-1.5 text-left text-mini text-fg2 transition-colors hover:bg-soft hover:text-fg"
            >
              <span className="min-w-0 flex-1 truncate">{model}</span>
              {model === value ? <span className="ml-2 text-kicker text-lime">●</span> : null}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
