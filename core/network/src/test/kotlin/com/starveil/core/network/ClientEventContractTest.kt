package com.starveil.core.network

import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/**
 * `POST v1.client/event` 的线上契约：表单字段、204 空 body、429 以状态码返回。
 *
 * 关键点：这条接口不是 `{code,msg,data}` 壳，Retrofit 方法必须是 `Response<Unit>`；
 * 若误用统一壳，204 会被当解析失败，客户端会一直重试。
 */
class ClientEventContractTest {

    private lateinit var server: MockWebServer
    private lateinit var api: ClientEventApi

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        api = ApiClient(
            host = server.url("/").toString(),
            signature = ApiSignature(secret = "test-secret"),
        ).clientEventApi
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `report posts form fields to client event path`() = runTest {
        server.enqueue(MockResponse().setResponseCode(204))

        val response = api.report(
            mapOf(
                "event" to "vod_card_click",
                "vod_id" to "952",
                "target" to "play",
                "position" to "assistant:2",
                "platform" to "android",
            ),
        )

        assertTrue(response.isSuccessful)
        assertEquals(204, response.code())
        val request = server.takeRequest()
        assertEquals("POST", request.method)
        assertEquals("/api/v1.client/event", request.path.orEmpty().substringBefore('?'))
        val body = request.body.readUtf8()
        assertTrue(body.contains("event=vod_card_click"))
        assertTrue(body.contains("vod_id=952"))
        assertTrue(body.contains("target=play"))
        // 表单编码会把冒号转义；服务端解析后仍是 assistant:2
        assertTrue(body.contains("position=assistant%3A2"))
        assertTrue(body.contains("platform=android"))
    }

    @Test
    fun `rate limit comes back as a status code not an exception`() = runTest {
        server.enqueue(MockResponse().setResponseCode(429))

        val response = api.report(mapOf("event" to "vod_card_click"))

        assertEquals(429, response.code())
    }
}
