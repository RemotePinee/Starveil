package com.starveil.core.network

import com.starveil.core.network.dto.AssistantChatRequestDto
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** `POST v1.assistant/chat`：JSON 请求体 + SSE 响应不能被 converter 吃掉。 */
class AssistantContractTest {

    private lateinit var server: MockWebServer
    private lateinit var api: AssistantApi

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        api = ApiClient(
            host = server.url("/").toString(),
            signature = ApiSignature(secret = "test-secret"),
        ).assistantApi
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `chat posts json and keeps the stream readable`() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setHeader("Content-Type", "text/event-stream")
                .setBody(
                    "data: {\"type\":\"meta\",\"tier\":\"guest\",\"degraded\":false}\n\n" +
                        "data: {\"type\":\"done\"}\n\n",
                ),
        )

        val response = api.chat(AssistantChatRequestDto("找悬疑剧"))
        val request = server.takeRequest()

        assertEquals("/api/v1.assistant/chat", request.path.orEmpty().substringBefore('?'))
        assertEquals("POST", request.method)
        assertTrue(request.body.readUtf8().contains("\"message\":\"找悬疑剧\""))
        assertTrue(response.isSuccessful)
        val body = requireNotNull(response.body()).use { it.string() }
        assertTrue(body.contains("\"type\":\"meta\""))
        assertTrue(body.contains("\"type\":\"done\""))
    }
}
