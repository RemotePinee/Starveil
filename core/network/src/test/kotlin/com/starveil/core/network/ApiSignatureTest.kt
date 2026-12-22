package com.starveil.core.network

import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

class ApiSignatureTest {

    private lateinit var server: MockWebServer

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `hmac sha256 matches go server cross platform vector`() {
        // 必须与 starveil-server/internal/transport/signature_test.go 中的固定向量逐字一致
        val expected = "94da044dfb0153fb24c43a94982f4c310bdddc2cadaf0542fd611a6282ead1d6"
        val got = ApiSignature(secret = "test-secret").sign(
            method = "GET",
            path = "/api/v1.vod",
            epochSeconds = 1700000000L,
        )
        assertEquals(expected, got.apiKey)
        assertEquals("1700000000", got.keyTime)
    }

    @Test
    fun `method case is normalized and tampering changes digest`() {
        val signer = ApiSignature(secret = "test-secret")
        val base = signer.sign(method = "GET", path = "/api/v1.vod", epochSeconds = 1700000000L)
        val lower = signer.sign(method = "get", path = "/api/v1.vod", epochSeconds = 1700000000L)
        assertEquals(base.apiKey, lower.apiKey)

        assertNotEquals(base.apiKey, signer.sign("POST", "/api/v1.vod", 1700000000L).apiKey)
        assertNotEquals(base.apiKey, signer.sign("GET", "/api/v1.user/detail", 1700000000L).apiKey)
        assertNotEquals(base.apiKey, signer.sign("GET", "/api/v1.vod", 1700000001L).apiKey)
        assertNotEquals(base.apiKey, ApiSignature("other-secret").sign("GET", "/api/v1.vod", 1700000000L).apiKey)
    }

    @Test
    fun `empty secret returns empty digest without throwing`() {
        val sig = ApiSignature(secret = "").sign(method = "GET", path = "/api/v1.vod", epochSeconds = 1700000000L)
        assertEquals("", sig.apiKey)
        assertEquals("1700000000", sig.keyTime)
    }

    @Test
    fun `interceptor only signs target host api paths`() {
        val client = OkHttpClient.Builder()
            .addInterceptor(
                ApiSignatureInterceptor(
                    signature = ApiSignature(secret = "test-secret"),
                    targetHost = server.hostName,
                ),
            )
            .build()

        // 1. 匹配后端 host + /api/ 路径：必须签名
        server.enqueue(MockResponse().setResponseCode(200))
        client.newCall(Request.Builder().url(server.url("/api/v1.vod?type=1")).build()).execute().close()
        val signedReq = server.takeRequest()
        val signedUrl = requireNotNull(signedReq.requestUrl)
        assertNotNull(signedUrl.queryParameter("apikey"))
        assertNotNull(signedUrl.queryParameter("keytime"))

        // 2. 非 /api/ 路径（如第三方解析站 /json）：绝不附加客户端签名参数
        server.enqueue(MockResponse().setResponseCode(200))
        client.newCall(Request.Builder().url(server.url("/json?url=https://example.com")).build()).execute().close()
        val thirdPartyReq = server.takeRequest()
        val thirdPartyUrl = requireNotNull(thirdPartyReq.requestUrl)
        assertNull(thirdPartyUrl.queryParameter("apikey"))
        assertNull(thirdPartyUrl.queryParameter("keytime"))
    }
}
