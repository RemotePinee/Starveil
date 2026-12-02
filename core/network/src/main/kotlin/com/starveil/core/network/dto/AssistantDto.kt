package com.starveil.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** `POST v1.assistant/chat` 的请求体：携带当前用户问题与客户端平台标识。 */
@Serializable
data class AssistantChatRequestDto(
    @SerialName("message") val message: String,
    @SerialName("platform") val platform: String = "android",
)

/** `POST v1.assistant/wishlist` 求片请求体与响应。 */
@Serializable
data class AssistantWishlistRequestDto(
    @SerialName("vod_name") val vodName: String,
    @SerialName("vod_year") val vodYear: String = "",
    @SerialName("type_name") val typeName: String = "",
)

@Serializable
data class AssistantWishlistResponseDto(
    @SerialName("recorded") val recorded: Boolean = false,
    @SerialName("hits") val hits: Int = 1,
)

/**
 * SSE 的 `data:` 事件。
 */
@Serializable
data class AssistantEventDto(
    @SerialName("type") val type: String = "",
    @SerialName("session_id") val sessionId: String? = null,
    @SerialName("tier") val tier: String? = null,
    @SerialName("degraded") val degraded: Boolean = false,
    @SerialName("degraded_reason") val degradedReason: String? = null,
    @SerialName("step") val step: String? = null,
    @SerialName("text") val text: String? = null,
    @SerialName("cards") val cards: List<AssistantCardDto> = emptyList(),
    @SerialName("code") val code: String? = null,
    @SerialName("message") val message: String? = null,
)

/** 助手结果卡。 */
@Serializable
data class AssistantCardDto(
    @SerialName("vod_id") val vodId: Int = 0,
    @SerialName("vod_name") val name: String = "",
    @SerialName("vod_pic") val poster: String? = null,
    @SerialName("vod_pic_slide") val backdrop: String? = null,
    @SerialName("vod_year") val year: String? = null,
    @SerialName("vod_area") val area: String? = null,
    @SerialName("type_name") val typeName: String? = null,
    @SerialName("vod_blurb") val blurb: String? = null,
    @SerialName("vod_score") val score: String? = null,
    @SerialName("vod_remarks") val remarks: String? = null,
    @SerialName("url_count") val urlCount: Int = 0,
    @SerialName("is_shortplay") val isShortPlay: Boolean = false,
    @SerialName("availability") val availability: String? = null,
    @SerialName("play_target") val playTarget: AssistantPlayTargetDto? = null,
    @SerialName("reason") val reason: String? = null,
)

/** 起播位置：`sid` 是线路 id，`episode` 是集号（1 起）。 */
@Serializable
data class AssistantPlayTargetDto(
    @SerialName("sid") val sid: Int = 0,
    @SerialName("episode") val episode: Int = 0,
)
