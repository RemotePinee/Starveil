/**
 * 模型密钥的读写状态：接后端 `GET/PUT admin/api/assistant/llm-key`。
 *
 * 后端只返回 `{configured, masked}`，页面永远拿不到明文；
 * 保存/清除走独立接口，不混进 settings 批量保存（批量 PUT 会拒绝 api_key 行）。
 */
import { useCallback, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { ApiKeyState } from './LlmApiKeyField';

type LLMKeyInfo = { configured: boolean; masked: string };

export function useLlmApiKey() {
  const [apiKey, setApiKey] = useState<ApiKeyState>({ configured: false, masked: '' });

  const load = useCallback(async () => {
    try {
      const info = await api.get<LLMKeyInfo>('assistant/llm-key', undefined, { silent: true });
      setApiKey({ configured: info.configured, masked: info.masked });
    } catch {
      // 读失败保持「未配置」态即可；设置页不该为这个弹全局错误
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const save = useCallback(
    async (key: string) => {
      await api.put('assistant/llm-key', { api_key: key });
      await load();
    },
    [load],
  );

  const clear = useCallback(async () => {
    await api.put('assistant/llm-key', { clear: true });
    await load();
  }, [load]);

  return { apiKey, saveApiKey: save, clearApiKey: clear };
}
