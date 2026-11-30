/**
 * 模型 API Key 字段：只写不读。
 *
 * 后端只返回 `{configured: bool, masked: "sk-****abcd"}`，页面永远拿不到可复制的明文。
 * 三种状态：
 * - 未配置：输入框可填，填了保存即配置；
 * - 已配置：显示「已配置（sk-****abcd）」，输入框留空表示不修改；
 * - 点「清除密钥」：二次确认后带 `clear_api_key=true` 提交，输入框与掩码一起清空。
 *
 * 硬约束（派单 + 安全检查）：
 * - 保存成功后立即清空输入框，不把值留在组件状态；
 * - key 不进日志、不进 localStorage、不进埋点、不进 URL。
 *
 * 后端接口未定，先用 typed mock；`assistant.llm.api_key` 的读接口到位后只换 fetch。
 */
import { useState } from 'react';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { useToast } from '@/components/ui/Toast';
import { Key } from '@phosphor-icons/react';

/** 后端掩码状态；接口未定时由父组件传入 mock。 */
export type ApiKeyState = {
  configured: boolean;
  /** 形如 `sk-****abcd`；未配置时为空串 */
  masked: string;
};

export function LlmApiKeyField({
  state,
  onSave,
  onClear,
}: {
  state: ApiKeyState;
  /** 保存新 key；成功后父组件负责清空输入框 */
  onSave: (key: string) => Promise<void>;
  /** 清除已配置的 key（调用方带 clear_api_key 标记） */
  onClear: () => Promise<void>;
}) {
  const confirm = useConfirm();
  const toast = useToast();
  const [draft, setDraft] = useState('');
  const [busy, setBusy] = useState(false);

  async function save() {
    const value = draft.trim();
    if (!value) return;
    setBusy(true);
    try {
      await onSave(value);
      // 保存成功立刻清空：值不留在组件状态里
      setDraft('');
      toast.success('密钥已保存');
    } catch {
      toast.error('密钥保存失败，请检查接口地址与密钥');
    } finally {
      setBusy(false);
    }
  }

  async function clear() {
    const ok = await confirm({
      title: '清除模型密钥？',
      body: '清除后 AI 助手将无法调用模型，C 端会降级为关键词搜索，直到重新配置。',
      okText: '清除',
      danger: true,
    });
    if (!ok) return;
    setBusy(true);
    try {
      await onClear();
      setDraft('');
      toast.success('密钥已清除');
    } catch {
      toast.error('清除失败，请重试');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-1 text-xs text-fg3">
        <Key className="size-3.5" aria-hidden />
        <span>模型 API Key</span>
        <span className="text-fg3">
          {state.configured ? `已配置（${state.masked || '已隐藏'}）` : '未配置'}
        </span>
      </div>

      <div className="flex items-center gap-2">
        <input
          type="password"
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          placeholder={state.configured ? '留空表示不修改' : '填写模型 API Key'}
          aria-label="模型 API Key"
          autoComplete="off"
          className="h-(--sf-control-height) min-w-0 flex-1 rounded-control bg-tile2 px-2 text-sm text-fg outline-none"
          disabled={busy}
        />
        <button
          type="button"
          className="btn btn-primary btn-sm"
          onClick={() => void save()}
          disabled={busy || !draft.trim()}
        >
          保存密钥
        </button>
        {state.configured ? (
          <button
            type="button"
            className="btn btn-danger-quiet btn-sm"
            onClick={() => void clear()}
            disabled={busy}
          >
            清除密钥
          </button>
        ) : null}
      </div>

      <p className="text-mini text-fg3">
        只写不读：保存后不会再显示明文。留空保存等于不修改。
      </p>
    </div>
  );
}
