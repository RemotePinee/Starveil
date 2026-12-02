package com.starveil.core.network

import com.starveil.core.network.dto.ApiEnvelopeDto
import com.starveil.core.network.dto.AssistantChatRequestDto
import com.starveil.core.network.dto.AssistantWishlistRequestDto
import com.starveil.core.network.dto.AssistantWishlistResponseDto
import okhttp3.ResponseBody
import retrofit2.Response
import retrofit2.http.Body
import retrofit2.http.POST
import retrofit2.http.Streaming

/**
 * AI 助手接口（SSE 聊天 + 未收录求片）。
 */
interface AssistantApi {

    @Streaming
    @POST(ApiPaths.ASSISTANT_CHAT)
    suspend fun chat(@Body body: AssistantChatRequestDto): Response<ResponseBody>

    @POST(ApiPaths.ASSISTANT_WISHLIST)
    suspend fun recordWishlist(
        @Body body: AssistantWishlistRequestDto,
    ): ApiEnvelopeDto<AssistantWishlistResponseDto>
}
