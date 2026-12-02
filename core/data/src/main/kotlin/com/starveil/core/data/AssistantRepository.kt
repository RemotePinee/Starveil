package com.starveil.core.data

import com.starveil.core.model.AssistantCard
import com.starveil.core.model.AssistantCardAvailability
import com.starveil.core.model.AssistantEvent
import com.starveil.core.model.AssistantPlayTarget
import com.starveil.core.network.AssistantApi
import com.starveil.core.network.dto.AssistantCardDto
import com.starveil.core.network.dto.AssistantChatRequestDto
import com.starveil.core.network.dto.AssistantEventDto
import com.starveil.core.network.dto.AssistantWishlistRequestDto
import java.io.IOException
import java.net.SocketTimeoutException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.serialization.json.Json
import okio.BufferedSource

/**
 * AI 助手聊天仓库。
 *
 * 只负责把 SSE 流翻译成 [AssistantEvent]：鉴权、配额、降级、模板回答全在服务端，
 * 客户端不判断可播状态、不拼回答。
 */
interface AssistantRepository {

    /** 发一句用户消息，按服务端 SSE 事件顺序吐出。空白消息不应调用。 */
    fun chat(message: String): Flow<AssistantEvent> = emptyFlow()

    /** 登记未收录影片的求片需求，返回累计求片次数。 */
    suspend fun recordWishlist(vodName: String, year: String?, typeName: String?): Int = 1
}

/**
 * 默认实现：JSON 请求 + SSE 响应逐行解析。
 *
 * SSE 格式按后端约定：每条 `data: <json>`，事件之间空行分隔；`[DONE]` 不使用（由
 * `{"type":"done"}` 收尾）。解析单条失败只丢这一条，不中断整轮——与协议里
 * "tool_calls 解析失败丢弃" 同一口径：一条坏数据不该让用户看到空白页。
 */
class DefaultAssistantRepository(
    private val api: AssistantApi,
) : AssistantRepository {

    private val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
        explicitNulls = false
    }

    override fun chat(message: String): Flow<AssistantEvent> = flow {
        val text = message.trim()
        if (text.isEmpty()) {
            emit(AssistantEvent.Error(CODE_INVALID_REQUEST, "请输入想看的内容"))
        } else {
            emitAll(stream(text))
        }
    }.flowOn(Dispatchers.IO)

    /** 真正发请求并逐条转发 SSE；错误也是事件，不算流异常。 */
    private fun stream(text: String): Flow<AssistantEvent> = flow {
        val response = try {
            api.chat(AssistantChatRequestDto(message = text))
        } catch (io: IOException) {
            emit(AssistantEvent.Error(CODE_NETWORK, networkMessage(io)))
            return@flow
        }
        val body = response.body()
        if (!response.isSuccessful || body == null) {
            emit(AssistantEvent.Error("http_${response.code()}", "助手暂时不可用，请稍后再试"))
            return@flow
        }
        try {
            body.use { payload -> readPayload(payload.source()) { emit(it) } }
        } catch (io: IOException) {
            emit(AssistantEvent.Error(CODE_NETWORK, networkMessage(io)))
        }
    }

    /** 按 SSE 空行分帧；末尾没有空行时补发最后一条。 */
    private suspend fun readPayload(
        source: BufferedSource,
        onEvent: suspend (AssistantEvent) -> Unit,
    ) {
        val buffer = StringBuilder()
        var line = source.readUtf8Line()
        while (line != null) {
            consumeLine(line, buffer, onEvent)
            line = source.readUtf8Line()
        }
        val event = decodeEvent(buffer)
        if (event != null) onEvent(event)
    }

    /** 处理一行：空行结束一帧，`data:` 追加内容，其余（注释/event/id）忽略。 */
    private suspend fun consumeLine(
        line: String,
        buffer: StringBuilder,
        onEvent: suspend (AssistantEvent) -> Unit,
    ) {
        if (line.isEmpty()) {
            val event = decodeEvent(buffer)
            if (event != null) onEvent(event)
            buffer.setLength(0)
        } else if (line.startsWith("data:")) {
            buffer.append(line.removePrefix("data:").trim())
        }
    }

    /** 把一条 SSE `data` 解成事件；坏 JSON / 未知 type 返回 null。 */
    private fun decodeEvent(buffer: StringBuilder): AssistantEvent? =
        if (buffer.isEmpty()) {
            null
        } else {
            runCatching { json.decodeFromString(AssistantEventDto.serializer(), buffer.toString()) }
                .getOrNull()
                ?.toDomain()
        }

    /** 网络异常只说人话，不把底层英文原文塞给用户。 */
    private fun networkMessage(io: IOException): String =
        if (io is SocketTimeoutException) "请求超时，请稍后再试" else "网络异常，请稍后再试"

    private fun AssistantEventDto.toDomain(): AssistantEvent? = when (type) {
        "meta" -> AssistantEvent.Meta(
            sessionId = sessionId,
            tier = tier,
            degraded = degraded,
            degradedReason = degradedReason,
        )
        "status" -> AssistantEvent.Status(step = step, text = text.orEmpty())
        "delta" -> AssistantEvent.Delta(text.orEmpty())
        "cards" -> AssistantEvent.Cards(cards.mapNotNull { it.toDomain() })
        "done" -> AssistantEvent.Done
        "error" -> AssistantEvent.Error(
            code = code.orEmpty().ifBlank { CODE_INTERNAL },
            message = message.orEmpty().ifBlank { "助手暂时不可用，请稍后再试" },
        )
        else -> null
    }

    override suspend fun recordWishlist(vodName: String, year: String?, typeName: String?): Int {
        val clean = vodName.trim()
        if (clean.isEmpty()) return 1
        return runCatching {
            api.recordWishlist(
                AssistantWishlistRequestDto(
                    vodName = clean,
                    vodYear = year.orEmpty(),
                    typeName = typeName.orEmpty(),
                ),
            ).data?.hits ?: 1
        }.getOrDefault(1)
    }

    private fun AssistantCardDto.toDomain(): AssistantCard? {
        val cardAvailability = when (availability) {
            "unlisted" -> AssistantCardAvailability.UNLISTED
            "app_only" -> AssistantCardAvailability.APP_ONLY
            else -> AssistantCardAvailability.PLAYABLE
        }
        val missingVodId = cardAvailability != AssistantCardAvailability.UNLISTED && vodId <= 0
        if (name.isBlank() || missingVodId) return null
        return AssistantCard(
            vodId = vodId,
            name = name,
            poster = poster?.takeIf { it.isNotBlank() },
            backdrop = backdrop?.takeIf { it.isNotBlank() },
            year = year?.takeIf { it.isNotBlank() },
            area = area?.takeIf { it.isNotBlank() },
            typeName = typeName?.takeIf { it.isNotBlank() },
            blurb = blurb?.takeIf { it.isNotBlank() },
            score = score?.takeIf { it.isNotBlank() },
            urlCount = urlCount,
            playTarget = playTarget?.takeIf { it.sid >= 0 && it.episode > 0 }
                ?.let { AssistantPlayTarget(sid = it.sid, episode = it.episode) },
            reason = reason?.takeIf { it.isNotBlank() },
            remarks = remarks?.takeIf { it.isNotBlank() },
            isShortPlay = isShortPlay,
            availability = cardAvailability,
        )
    }

    private companion object {
        const val CODE_INVALID_REQUEST = "invalid_request"
        const val CODE_NETWORK = "network"
        const val CODE_INTERNAL = "internal"
    }
}
