package com.starveil.core.model

/** 助手结果卡在当前端的可用性状态。 */
enum class AssistantCardAvailability {
    PLAYABLE,
    APP_ONLY,
    UNLISTED,
}

/**
 * 助手返回的影片卡。
 *
 * 服务端已经选好可播线路（[playTarget]）与短剧/未收录状态（[isShortPlay] / [availability]），
 * 客户端直接按状态渲染与导航。
 */
data class AssistantCard(
    val vodId: Int,
    val name: String,
    val poster: String?,
    val backdrop: String?,
    val year: String?,
    val area: String?,
    val typeName: String?,
    val blurb: String?,
    val score: String?,
    val urlCount: Int,
    val playTarget: AssistantPlayTarget?,
    val reason: String?,
    val remarks: String? = null,
    val isShortPlay: Boolean = false,
    val availability: AssistantCardAvailability = AssistantCardAvailability.PLAYABLE,
)

/** 服务端选好的起播位置：线路 id + 集号（1 起，与详情 nid 同口径）。 */
data class AssistantPlayTarget(
    val sid: Int,
    val episode: Int,
)

/**
 * 助手 SSE 事件，与后端 `data: {...}` 的 `type` 对应。
 */
sealed interface AssistantEvent {

    data class Meta(
        val sessionId: String?,
        val tier: String?,
        val degraded: Boolean,
        val degradedReason: String?,
    ) : AssistantEvent

    data class Status(
        val step: String?,
        val text: String,
    ) : AssistantEvent

    data class Delta(val text: String) : AssistantEvent

    data class Cards(val cards: List<AssistantCard>) : AssistantEvent

    data object Done : AssistantEvent

    data class Error(val code: String, val message: String) : AssistantEvent
}
