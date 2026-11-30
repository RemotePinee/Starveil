package com.starveil.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** `POST v1.assistant/chat` 的请求体：只带当前这句用户输入，历史由服务端会话维护。 */
@Serializable
data class AssistantChatRequestDto(
    @SerialName("message") val message: String,
)

/**
 * SSE 的 `data:` 事件。
 *
 * 一个 DTO 装所有 `type`：解码时服务端给哪些字段就取哪些，缺省不影响其它事件。
 * `cards` 里字段沿用现有 VOD 命名，避免再维护一套映射。
 */
@Serializable
data class AssistantEventDto(
    @SerialName("type") val type: String = "",
    @SerialName("session_id") val sessionId: String? = null,
    @SerialName("tier") val tier: String? = null,
    @SerialName("degraded") val degraded: Boolean = false,
    @SerialName("degraded_reason") val degradedReason: String? = null,
    @SerialName("text") val text: String? = null,
    @SerialName("cards") val cards: List<AssistantCardDto> = emptyList(),
    @SerialName("code") val code: String? = null,
    @SerialName("message") val message: String? = null,
)

/** 助手结果卡；`play_target` 为 null 表示服务端认为当前没有可播线路。 */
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
    @SerialName("url_count") val urlCount: Int = 0,
    @SerialName("play_target") val playTarget: AssistantPlayTargetDto? = null,
    @SerialName("reason") val reason: String? = null,
)

/** 起播位置：`sid` 是线路 id，`episode` 是集号（1 起）。 */
@Serializable
data class AssistantPlayTargetDto(
    @SerialName("sid") val sid: Int = 0,
    @SerialName("episode") val episode: Int = 0,
)
