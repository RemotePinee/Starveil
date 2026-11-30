/**
 * 模型密钥的读写状态：从 SettingsPage 拆出（页面已贴 450 行闸门）。
 *
 * 后端只返回 `{configured, masked}`，页面永远拿不到明文；
 * 保存/清除走独立接口，不混进 settings 批量保存。
 *
 * TODO(llm-config PR): 后端 `POST admin/assistant/llm-key` 定稿后，
 * 把 save/clear 里的本地 setState 换成真实请求 + 回读 masked。
 */
import { useState } from 'react';
import type { ApiKeyState } from './LlmApiKeyField';

export function useLlmApiKey() {
  const [apiKey, setApiKey] = useState<ApiKeyState>({ configured: false, masked: '' });

  async function save(key: string) {
    const tail = key.slice(-4);
    setApiKey({ configured: true, masked: `sk-****${tail}` });
  }

  async function clear() {
    setApiKey({ configured: false, masked: '' });
  }

  return { apiKey, saveApiKey: save, clearApiKey: clear };
}
