/**
 * AI 助手接口契约（等后端 DTO 定稿后替换为真实调用）。
 *
 * 后端分工：`internal/assistant/` 独立 bounded context，C 端走 SSE
 * `v1.assistant/chat`，事件 `meta/delta/tool/cards/done/error`。
 *
 * 当前用 typed mock 搭壳：类型按架构 v7 描述写，后端 DTO 一到位只替换
 * fetchAssistantStream 的实现，页面不用改。
 */

/** 助手返回的一张片卡：只含 DB 真实字段，不含模型编造的清晰度/权益/可播状态。 */
export type AssistantCard = {
  vod_id: number;
  vod_name: string;
  vod_pic: string;
  vod_pic_slide?: string;
  type_name?: string;
  vod_year?: string;
  vod_area?: string;
  vod_remarks?: string;
  /** 只展示真实字段，无则不显示 */
  vod_score?: string;
  /** 播放目标：没有可播线路时为 undefined，卡片右下播放按钮隐藏 */
  play_target?: { sid: number; ep: number };
  /** 相似推荐重排理由，只在 rerank 开启时出现 */
  reason?: string;
};

/** 一次对话的降级状态：超配额或模型不可用时走关键词搜索。 */
export type AssistantDegraded = {
  degraded: true;
  /** 只有日额度完全耗尽时才有，一次性提示 */
  notice?: string;
};

export type AssistantResult = {
  /** 服务端模板拼的回答文本 */
  text: string;
  cards: AssistantCard[];
  degraded?: AssistantDegraded;
};

/**
 * 发一条消息并流式接收。
 *
 * 现在返回 Promise<AssistantResult>（mock）；后端 SSE 就绪后改成
 * 读取 ReadableStream、按事件回调更新 onDelta。
 */
export async function askAssistant(
  _message: string,
  _sessionId?: string,
): Promise<AssistantResult> {
  // TODO(DTO): 后端 v1.assistant/chat 落地后替换为真实 SSE 调用
  await new Promise<void>((resolve) => {
    setTimeout(resolve, 300);
  });
  return {
    text: '助手接口还没接通（等后端 DTO）。这里是占位回答。',
    cards: [],
    degraded: { degraded: true, notice: 'AI 助手正在接入中' },
  };
}
