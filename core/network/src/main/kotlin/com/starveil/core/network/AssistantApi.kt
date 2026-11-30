package com.starveil.core.network

import com.starveil.core.network.dto.AssistantChatRequestDto
import okhttp3.ResponseBody
import retrofit2.Response
import retrofit2.http.Body
import retrofit2.http.POST
import retrofit2.http.Streaming

/**
 * AI 助手聊天（`POST v1.assistant/chat`）。
 *
 * 请求是 JSON，响应是 **SSE 流**，所以返回 `Response<ResponseBody>` 而不是统一壳：
 * - `@Streaming` 不能省，否则 OkHttp 会先把整个响应读完再交给调用方，流式失效；
 * - 会话靠服务端 HttpOnly cookie（`sf_assistant`）维持，客户端不传历史；
 * - 非 200 时 body 是错误页/空，不在这里解析，由仓库层给统一错误事件。
 */
interface AssistantApi {

    @Streaming
    @POST(ApiPaths.ASSISTANT_CHAT)
    suspend fun chat(@Body body: AssistantChatRequestDto): Response<ResponseBody>
}
