package com.starveil.core.data

import com.starveil.core.model.AssistantCardAvailability
import com.starveil.core.model.AssistantEvent
import com.starveil.core.network.AssistantApi
import com.starveil.core.network.dto.ApiEnvelopeDto
import com.starveil.core.network.dto.AssistantChatRequestDto
import com.starveil.core.network.dto.AssistantWishlistRequestDto
import com.starveil.core.network.dto.AssistantWishlistResponseDto
import java.io.IOException
import java.net.SocketTimeoutException
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.test.runTest
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.ResponseBody
import okhttp3.ResponseBody.Companion.toResponseBody
import okio.Buffer
import okio.BufferedSource
import okio.ForwardingSource
import okio.buffer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import retrofit2.Response

/**
 * SSE 解析与错误映射。
 *
 * 直接给 `Response<ResponseBody>` 喂字符串，不启 MockWebServer：要验证的是事件流语义
 * （分帧、坏 JSON 丢弃、降级 meta、卡片字段映射），不是 HTTP 栈。
 */
class AssistantRepositoryTest {

    @Test
    fun `events are parsed in order and cards are mapped`() = runTest {
        val body = """
            data: {"type":"meta","session_id":"s1","tier":"guest","degraded":false}

            data: {"type":"delta","text":"找到 1 部："}

            data: {"type":"cards","cards":[{"vod_id":952,"vod_name":"繁花","vod_pic":"p","vod_year":"2023","vod_area":"内地","type_name":"剧集","vod_blurb":"简介","vod_score":"8.7","url_count":3,"play_target":{"sid":0,"episode":1},"reason":null}]}

            data: {"type":"done"}

        """.trimIndent()

        val repository = DefaultAssistantRepository(FakeAssistantApi(body))
        val events = repository.chat("找一部剧").toList()

        assertEquals(4, events.size)
        assertTrue(events[0] is AssistantEvent.Meta)
        assertEquals("s1", (events[0] as AssistantEvent.Meta).sessionId)
        assertEquals("找到 1 部：", (events[1] as AssistantEvent.Delta).text)
        val card = (events[2] as AssistantEvent.Cards).cards.single()
        assertEquals(952, card.vodId)
        assertEquals("繁花", card.name)
        assertEquals(3, card.urlCount)
        assertEquals(0, card.playTarget?.sid)
        assertEquals(1, card.playTarget?.episode)
        assertEquals(AssistantEvent.Done, events[3])
    }

    @Test
    fun `calling the api sends the trimmed message`() = runTest {
        val api = FakeAssistantApi("")
        DefaultAssistantRepository(api).chat("  找悬疑剧  ").toList()

        assertEquals("找悬疑剧", api.lastRequest?.message)
    }

    @Test
    fun `bad json and unknown event types are dropped without breaking the stream`() = runTest {
        val body = """
            data: {not-json}

            data: {"type":"unknown"}

            data: {"type":"delta","text":"还在"}

        """.trimIndent()

        val events = DefaultAssistantRepository(FakeAssistantApi(body)).chat("x").toList()

        assertEquals(1, events.size)
        assertEquals("还在", (events.single() as AssistantEvent.Delta).text)
    }

    @Test
    fun `degraded meta keeps the reason for the ui`() = runTest {
        val body = """
            data: {"type":"meta","tier":"guest","degraded":true,"degraded_reason":"quota_exceeded"}

        """.trimIndent()

        val meta = DefaultAssistantRepository(FakeAssistantApi(body)).chat("x").toList()
            .single() as AssistantEvent.Meta

        assertTrue(meta.degraded)
        assertEquals("quota_exceeded", meta.degradedReason)
    }

    @Test
    fun `http failure becomes a retryable error event`() = runTest {
        val api = FakeAssistantApi("", code = 503)
        val events = DefaultAssistantRepository(api).chat("x").toList()

        val error = events.single() as AssistantEvent.Error
        assertEquals("http_503", error.code)
    }

    @Test
    fun `network exception becomes one error event`() = runTest {
        val api = FakeAssistantApi("").apply { failure = IOException("timeout") }
        val events = DefaultAssistantRepository(api).chat("x").toList()

        assertEquals("network", (events.single() as AssistantEvent.Error).code)
    }

    @Test
    fun `blank message never hits the network`() = runTest {
        val api = FakeAssistantApi("")
        val events = DefaultAssistantRepository(api).chat("   ").toList()

        assertEquals("invalid_request", (events.single() as AssistantEvent.Error).code)
        assertEquals(0, api.calls)
    }

    @Test
    fun `stream read timeout becomes a retryable error event`() = runTest {
        val api = FakeAssistantApi("").apply { streamFailure = SocketTimeoutException("timeout") }
        val events = DefaultAssistantRepository(api).chat("x").toList()

        val err = events.single() as AssistantEvent.Error
        assertEquals("network", err.code)
        assertEquals("请求超时，请稍后再试", err.message)
    }

    @Test
    fun `parses status event and unlisted card availability`() = runTest {
        val sse = """
            event: status
            data: {"type":"status","step":"search_vod","text":"正在检索片库…"}

            event: cards
            data: {"type":"cards","cards":[{"vod_id":0,"vod_name":"周处除三害","availability":"unlisted","reason":"热门电影"}]}

            event: done
            data: {"type":"done"}
        """.trimIndent()
        val api = FakeAssistantApi(sse)
        val events = DefaultAssistantRepository(api).chat("周处除三害").toList()

        assertTrue(events[0] is AssistantEvent.Status)
        assertEquals("正在检索片库…", (events[0] as AssistantEvent.Status).text)
        val cards = (events[1] as AssistantEvent.Cards).cards
        assertEquals(1, cards.size)
        assertEquals(AssistantCardAvailability.UNLISTED, cards[0].availability)
        assertEquals(0, cards[0].vodId)
        assertEquals(3, DefaultAssistantRepository(api).recordWishlist("周处除三害", "2023", "犯罪"))
    }
}

private class FakeAssistantApi(
    private val body: String,
    private val code: Int = 200,
) : AssistantApi {

    var calls = 0
    var lastRequest: AssistantChatRequestDto? = null
    var failure: IOException? = null
    var streamFailure: IOException? = null

    override suspend fun chat(body: AssistantChatRequestDto): Response<ResponseBody> {
        calls += 1
        lastRequest = body
        failure?.let { throw it }
        val streamErr = streamFailure
        val payload = if (streamErr != null) {
            object : ResponseBody() {
                override fun contentType() = "text/event-stream".toMediaType()
                override fun contentLength() = -1L
                override fun source(): BufferedSource = object : ForwardingSource(Buffer()) {
                    override fun read(sink: Buffer, byteCount: Long): Long = throw streamErr
                }.buffer()
            }
        } else {
            this.body.toResponseBody("text/event-stream".toMediaType())
        }
        return if (code in 200..299) {
            Response.success(payload)
        } else {
            Response.error(code, "".toResponseBody("text/plain".toMediaType()))
        }
    }

    override suspend fun recordWishlist(
        body: AssistantWishlistRequestDto,
    ): ApiEnvelopeDto<AssistantWishlistResponseDto> = ApiEnvelopeDto(
        code = 200,
        msg = "ok",
        data = AssistantWishlistResponseDto(recorded = true, hits = 3),
    )
}
