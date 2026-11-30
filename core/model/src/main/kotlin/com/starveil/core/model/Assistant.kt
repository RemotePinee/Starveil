package com.starveil.core.model

/**
 * 助手返回的影片卡。
 *
 * 字段与后端 `v1.assistant/chat` 的 `AssistantCard` 一一对应，但只保留客户端要展示的：
 * 服务端已经选好可播线路（[playTarget]），客户端不再自己判断清晰度/可播状态。
 * [reason] 只在后台开启 rerank 时下发，其他时候为 null。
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
)

/** 服务端选好的起播位置：线路 id + 集号（1 起，与详情 nid 同口径）。 */
data class AssistantPlayTarget(
    val sid: Int,
    val episode: Int,
)

/**
 * 助手 SSE 事件，与后端 `data: {...}` 的 `type` 对应。
 *
 * [Meta] 一定先到（带 tier 与降级信息）；[Delta] 可多条；[Cards] 最多一条；
 * 降级时可能没有 [Delta]；[Done] 收尾；[Error] 极少出现（请求非法/内部错误）。
 */
sealed interface AssistantEvent {

    data class Meta(
        val sessionId: String?,
        val tier: String?,
        val degraded: Boolean,
        val degradedReason: String?,
    ) : AssistantEvent

    data class Delta(val text: String) : AssistantEvent

    data class Cards(val cards: List<AssistantCard>) : AssistantEvent

    data object Done : AssistantEvent

    data class Error(val code: String, val message: String) : AssistantEvent
}
