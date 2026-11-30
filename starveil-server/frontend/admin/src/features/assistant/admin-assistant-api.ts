/**
 * 后台助手契约（`POST /admin/api/assistant/chat`）。
 *
 * 请求：JSON `{message}`，需 admin 会话 + `sf_csrf` 双提交（api.post 已自动带）。
 * 响应：`{answer, usage}`；`caller=admin` 单独计量成本，不限次数。
 *
 * 后端 chat PR 未出，先用 typed mock 搭壳；接口到位只换 askAdminAssistant 的实现。
 */
import { api } from '@/lib/api';

export type AdminAssistantUsage = {
  input_tokens: number;
  output_tokens: number;
};

export type AdminAssistantResult = {
  answer: string;
  usage: AdminAssistantUsage;
};

/**
 * 问后台助手。
 *
 * 后端约束：只基于设置项值与帮助文档回答，不碰 C 端卡片/播放数据，
 * 不接收 schema/表名/密钥。
 */
export async function askAdminAssistant(message: string): Promise<AdminAssistantResult> {
  // TODO(chat PR): 后端 /admin/api/assistant/chat 落地后删掉 mock，换成：
  // return api.post<AdminAssistantResult>('assistant/chat', { message });
  void api;
  void message;
  return {
    answer: '后台助手接口还没接通（等后端 chat PR）。这里是占位回答。',
    usage: { input_tokens: 0, output_tokens: 0 },
  };
}
